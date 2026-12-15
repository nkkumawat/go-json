# Integration and migration guide

## 1. Add the module

```bash
go get github.com/nkkumawat/go-json
```

The module path is set in `go.mod`; change it there if the repository lives
elsewhere. Minimum Go version: the one declared in `go.mod`.

## 2. Replace the import

The package-level API mirrors `encoding/json`, so the usual migration is an
import alias:

```go
import json "github.com/nkkumawat/go-json" // was: "encoding/json"
```

`json.Marshal`, `json.Unmarshal`, `json.Valid`, `json.MarshalIndent`,
`json.Compact`, `json.Indent`, `json.NewEncoder`, `json.NewDecoder`,
`json.Number`, `json.RawMessage`, `json.Marshaler`, `json.Unmarshaler` keep
working. Types that implement `MarshalJSON`/`UnmarshalJSON` need no change.

Things to check when migrating (full list in
[COMPATIBILITY.md](COMPATIBILITY.md)):

| If your code does this | Do this |
|---|---|
| `errors.As(err, &syntaxErr)` with `*encoding/json.SyntaxError` | Use `*fastjson.SyntaxError` |
| Reads a destination after `Unmarshal` returned an error | Don't; it may be partially filled |
| Uses `Decoder.Token` / `Decoder.More` | Keep `encoding/json` for that code path |
| Compares error strings | Compare error types instead |

A low-risk rollout: switch one service or handler, run its tests, then
shadow-compare outputs in staging (`bytes.Equal(std, fast)`) before a wider
change. The library's own differential tests can be extended with your
types: add them to `diff_test.go` or copy the pattern.

## 3. Choosing the right call

| Situation | Use | Why |
|---|---|---|
| General purpose | `Marshal` / `Unmarshal` | Standard semantics |
| Writing to an `http.ResponseWriter`, file or socket repeatedly | A long-lived `Encoder`, or `AppendMarshal` into a reused buffer | No per-call allocation |
| You already have a `string` (query param, DB column, message attribute) | `UnmarshalFromString` | Skips the `[]byte(s)` copy |
| You need the result as a `string` | `MarshalToString` | One allocation; no separate `string(b)` conversion |
| You need one or two fields from a large body | `Get`, `GetString`, ... | No decoding, no allocation |
| Output is not embedded in HTML and key order does not matter | `fastjson.Fast.Marshal` | Skips key sorting and HTML escaping |
| Input buffer is yours and outlives the decoded value | `Options{ZeroCopy: true}.Unmarshal` | No string allocations |
| Strict request validation | `Options{DisallowUnknownFields: true}` | Rejects unknown keys |
| IDs above 2^53 in dynamic documents | `Options{UseNumber: true}` | Keeps numeric precision |

### HTTP handler example

```go
var bufPool = sync.Pool{New: func() any { b := make([]byte, 0, 4096); return &b }}

func handler(w http.ResponseWriter, r *http.Request) {
    body, err := io.ReadAll(r.Body)
    if err != nil {
        http.Error(w, "bad request", http.StatusBadRequest)
        return
    }
    var req CreateOrderRequest
    if err := fastjson.Unmarshal(body, &req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    resp := process(req)

    bp := bufPool.Get().(*[]byte)
    out, err := fastjson.AppendMarshal((*bp)[:0], resp)
    if err == nil {
        w.Header().Set("Content-Type", "application/json")
        w.Write(out)
    }
    *bp = out[:0]
    bufPool.Put(bp)
}
```

### Streaming (NDJSON, queues)

```go
dec := fastjson.NewDecoder(conn)
for {
    var ev Event
    if err := dec.Decode(&ev); err == io.EOF {
        break
    } else if err != nil {
        return err
    }
    handle(ev)
}
```

### Peeking into a payload

```go
// Route on one field without decoding a large message.
kind, err := fastjson.GetString(msg, "meta", "event_type")
```

## 4. ZeroCopy rules

`Options{ZeroCopy: true}` makes decoded strings point into the input.

- With `[]byte` input: do not modify or reuse the buffer (for example a
  pooled read buffer) while any decoded value is alive. Violating this
  silently changes "immutable" strings.
- With `string` input: always memory-safe.
- In both cases a small retained string keeps the whole input alive. Do not
  enable it when a few fields from large payloads are stored long-term
  (caches, maps); copy those fields with `strings.Clone` or leave it off.

It is off by default for these reasons.

## 5. Operational notes

- **Thread safety**: package functions and `Options` methods are safe for
  concurrent use; `Encoder` and `Decoder` are not.
- **Memory**: codecs are cached per type for the life of the process (same
  as `encoding/json`). Scratch buffers are pooled with size caps.
- **Untrusted input**: nesting depth is capped at 10000; malformed input
  returns an error and never panics (fuzz-tested). Like `encoding/json`,
  there is no cap on document size; limit request bodies with
  `http.MaxBytesReader`.
- **Go upgrades**: the library uses `unsafe` for interface, slice and string
  headers and for field offsets obtained from `reflect`. These layouts have
  been stable for many releases, but run `go test -race ./...` (which
  enables pointer checking) when upgrading Go.
- **Security review**: this guide is not an authoritative security or
  compliance source; route questions about handling regulated data to the
  Security/Compliance owners.

## 6. Running the checks

```bash
go test ./...
go test -race ./...
go test -run '^$' -fuzz FuzzUnmarshal -fuzztime 30s .
go test -run '^$' -fuzz FuzzMarshal   -fuzztime 30s .
go test -run '^$' -fuzz FuzzGetSet    -fuzztime 30s .

# Benchmarks live in their own module so comparison libraries do not
# become dependencies of fastjson.
cd benchmarks
go test -run '^$' -bench . -benchmem -count 6 | tee results/bench.txt
go run golang.org/x/perf/cmd/benchstat -col /lib results/bench.txt
```

(`go test -fuzz` accepts a single fuzz target per run, hence the three
commands.)

# go-json (package `fastjson`)

![go-json: a fast JSON library for Go that behaves like encoding/json](assets/social-preview.png)

A JSON library for Go that behaves like `encoding/json` and is measurably
faster. No dependencies outside the standard library, no assembly, no code
generation step.

```go
import fastjson "github.com/nkkumawat/go-json"
```

Requires Go 1.24 or newer.

## Measured performance

Apple M3 Pro (darwin/arm64), Go 1.26.5, medians of 10 interleaved passes.
Full tables, method and caveats: [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

| Geomean over 11 scenarios, vs `encoding/json` | Marshal | Unmarshal |
|---|---:|---:|
| fastjson (std-compatible) | 2.04x faster | 4.65x faster |
| fastjson (`Fast` / `ZeroCopy`) | 2.42x faster | 5.49x faster |
| goccy/go-json | 2.40x faster | 5.19x faster |
| sonic (default config, arm64) | 0.90x (slower) | 5.16x faster |

`Marshal` makes one allocation per call; `AppendMarshal` and `Encoder` make
none once warm.

**Be aware:** on this machine goccy/go-json is still faster than fastjson on
typed structs (fastjson takes about 1.18x goccy's time encoding, 1.12x
decoding by geomean). fastjson is ahead only on dynamic `map[string]any` /
`any` documents and `map[string]string` decoding. amd64 was not measured,
and sonic's arm64 results do not represent its amd64 performance. If raw
throughput is your only criterion, read the recommendation section of the
benchmark report first.

## API

```go
// Drop-in equivalents of encoding/json
func Marshal(v any) ([]byte, error)
func MarshalIndent(v any, prefix, indent string) ([]byte, error)
func Unmarshal(data []byte, v any) error
func Valid(data []byte) bool
func Compact(dst *bytes.Buffer, src []byte) error
func Indent(dst *bytes.Buffer, src []byte, prefix, indent string) error
func NewEncoder(w io.Writer) *Encoder
func NewDecoder(r io.Reader) *Decoder

// Additions
func MarshalToString(v any) (string, error)
func AppendMarshal(dst []byte, v any) ([]byte, error) // zero allocations
func UnmarshalFromString(data string, v any) error    // no copy of the input
func ValidString(s string) bool
func AppendCompact(dst, src []byte) ([]byte, error)
func AppendIndent(dst, src []byte, prefix, indent string) ([]byte, error)

// Field access without decoding the document
func Get(data []byte, path ...string) ([]byte, error)
func GetString / GetInt64 / GetFloat64 / GetBool(data []byte, path ...string)
func Set(data []byte, value []byte, path ...string) ([]byte, error)
func Delete(data []byte, path ...string) ([]byte, error)
```

Behaviour is configured with an `Options` value:

```go
type Options struct {
    NoEscapeHTML          bool // do not escape <, >, &
    UnsortedMapKeys       bool // skip map key sorting
    UseNumber             bool // decode numbers in interfaces as Number
    DisallowUnknownFields bool
    ZeroCopy              bool // decoded strings alias the input buffer
}

var Std  = Options{}                                          // encoding/json behaviour
var Fast = Options{NoEscapeHTML: true, UnsortedMapKeys: true} // fastest safe encoding
```

`ZeroCopy` is opt-in because the decoded strings keep the input buffer alive
and change if the caller modifies it afterwards.

## Example

```go
type User struct {
    ID   int64  `json:"id"`
    Name string `json:"name"`
}

b, err := fastjson.Marshal(User{ID: 1, Name: "a"})

var u User
err = fastjson.Unmarshal(b, &u)

name, err := fastjson.GetString(b, "name")

buf = buf[:0]
buf, err = fastjson.AppendMarshal(buf, &u) // reuse buf across calls
```

More in [example_test.go](example_test.go).

## Compatibility

Struct tags (`omitempty`, `omitzero`, `string`, `-`), embedded structs,
`Marshaler`/`Unmarshaler`, `TextMarshaler`/`TextUnmarshaler`, `Number`,
`RawMessage`, HTML escaping, sorted map keys, case-insensitive field
matching and invalid UTF-8 replacement follow `encoding/json`. Error types
are aliases of the standard library's, so `errors.As` keeps working.

Known differences (`Decoder.Token`/`More` are not implemented, a few error
message texts, byte-exact key matching in `Get`) are listed in
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md).

## Verification

```bash
go test ./...                               # unit, edge-case, differential tests
go test -race ./...
go test -run '^$' -fuzz FuzzUnmarshal -fuzztime 60s .   # also FuzzMarshal, FuzzGetSet
cd benchmarks && go test -run '^$' -bench . -benchmem
```

The differential tests compare output, decoded values and errors against
`encoding/json` for randomly generated values and a corpus of valid and
malformed documents. The package uses `unsafe` internally (documented in the
architecture notes); the test suite passes under `-race`, which enables
`checkptr`.

## Documentation

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): design, the libraries studied, what was rejected and why
- [docs/BENCHMARKS.md](docs/BENCHMARKS.md): benchmark comparison and profiling results
- [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md): differences from `encoding/json`
- [docs/INTEGRATION.md](docs/INTEGRATION.md): migration and production guidance

## Status

New code that has not yet run in production. It has been tested and fuzzed
against the standard library, but roll it out behind a flag and compare
outputs on real traffic before relying on it.

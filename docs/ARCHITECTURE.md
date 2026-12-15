# Architecture

This document explains how `fastjson` is built, which alternatives were
considered, and why. Performance claims are backed by
[BENCHMARKS.md](BENCHMARKS.md); behavioural claims by the test suite.

## 1. Goals and constraints

1. Same observable behaviour as `encoding/json` for the common API, so the
   library can be dropped into existing services.
2. Lower latency, fewer allocations and less GC pressure than
   `encoding/json`.
3. Pure Go, no cgo, no assembly, no code generation step, zero third-party
   dependencies (`go.mod` has no `require`).
4. Memory safe on malformed input; safe for concurrent use.

## 2. Prior art (what was evaluated)

Sources: the public repositories of each project, plus measurements on this
machine (see BENCHMARKS.md). Statements about internals are from reading
those code bases; where something is an inference it is marked as such.

| Library | Core technique | Strengths | Limitations relevant here |
|---|---|---|---|
| `encoding/json` | `reflect.Value` driven encoders cached per type; decoder runs a byte-at-a-time state-machine scanner twice (validate, then decode) | Reference behaviour, safe, no `unsafe` | Reflection on every value, two passes when decoding, an allocation per decoded field name / number literal, many small allocations |
| `json-iterator/go` | Per-type encoder/decoder objects over `unsafe.Pointer` (via `reflect2`), iterator-style parser | Good compatibility mode | Interface dispatch per value; compatibility config sorts map keys by re-encoding; slower than the newer libraries on every scenario measured here |
| `segmentio/encoding` | Per-type function closures over `unsafe.Pointer`, hand-written parser | Simple design, very fast encoder for small structs | Decoder allocates large temporary buffers on some payloads (5.8 MB/op on the 700 KB document here) |
| `goccy/go-json` | Compiles each type to an opcode program run by a VM over `unsafe.Pointer` | Fastest pure-Go library in most of our measurements | Much larger code base (generated VM variants) to audit; no compatibility guarantee verified here beyond what our benchmarks exercise |
| `bytedance/sonic` | JIT-compiled codecs plus SIMD routines written in C and translated to Go assembly | Designed for amd64, where its README reports the best numbers (not measured here: no amd64 hardware) | Tied to specific Go versions (build tags in v1.16.0: `!go1.28`) and falls back to `encoding/json` elsewhere. In v1.16.0 the `internal/jit` package only has amd64 sources; on this arm64 machine sonic was slower than `encoding/json` for encoding small and medium structs (see BENCHMARKS.md) |

Take-aways that shaped the design:

- The big, portable wins come from (a) not using `reflect.Value` on the hot
  path, (b) decoding in a single pass directly into the destination, and
  (c) avoiding allocations. All the fast libraries do these three things.
- JIT and hand-written SIMD assembly add another step on amd64 but cost
  portability, auditability and Go-version independence. They were rejected
  (section 7).

## 3. Overview

```
            Marshal(v)                                   Unmarshal(data, &v)
                |                                               |
   type pointer of v (from the interface header)    type pointer of &v
                |                                               |
     lock-free copy-on-write map lookup  ---------------------- same
                |                                               |
   compiled encFunc tree for the type           compiled decFunc tree for the type
                |                                               |
   append into pooled / caller buffer            single pass over data, writing
                                                 straight into the destination
```

Files:

| File | Responsibility |
|---|---|
| `api.go` | Public functions, `Options` |
| `encode.go` | Encoder state, type-encoder builder and cache, primitives, pointers, slices, interfaces |
| `encode_struct.go` | Struct encoder, `omitempty` / `omitzero` / `,string` |
| `encode_map.go` | Map encoders (native fast paths and reflection fallback) |
| `encode_string.go` | String escaping, float and integer formatting |
| `decode.go` | Decoder state, string scanning / unescaping, number parsing |
| `decode_types.go` | Type-decoder builder and cache, primitives, pointers, interfaces, slices, arrays, dynamic (`any`) values |
| `decode_struct.go` | Struct decoder, field lookup, `,string`, map decoders |
| `fields.go` | Struct field resolution (port of the `encoding/json` rules) |
| `skip.go` | Validating scanner (`Valid`, value skipping) |
| `get.go` | `Get` / `Set` / `Delete` on encoded documents |
| `stream.go` | `Encoder` / `Decoder` |
| `indent.go` | `Compact` / `Indent` |
| `internal_unsafe.go` | The small set of `unsafe` helpers (section 8) |

## 4. Type compilation and caching

For each Go type the builder produces one function:

```go
type encFunc func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error)
type decFunc func(d *decodeState, p unsafe.Pointer) error
```

`p` points at the value in memory. A struct encoder is a flat slice of field
descriptors (pre-encoded `"name":` bytes, offset, opcode, function); the most
common primitive kinds are dispatched by an inline `switch` on the opcode
rather than an indirect call. Recursive types are handled with late-bound
placeholders, and nothing is published to the cache until the whole type
tree is complete, so other goroutines never observe a half-built codec.

- **Top-level cache**: `map[typePointer]*codec` behind an `atomic.Pointer`,
  replaced copy-on-write under a mutex. Lookups are a single lock-free map
  read. The cache grows by one entry per distinct type passed to
  `Marshal`/`Unmarshal`, so it is bounded by the number of types in the
  program (the same policy as `encoding/json`). Programs that create
  unbounded numbers of types at run time with `reflect.StructOf` would grow
  it, as they would with the standard library.
- **Addressability**: `encoding/json` only uses pointer-receiver
  `MarshalJSON`/`MarshalText` methods on addressable values. To reproduce
  that, encoders are built per `(type, addressable)` pair.
- The output buffer is passed and returned by value so the slice header
  stays in registers instead of being loaded from and stored to the state
  on every append.

## 5. Encoding

- **Strings**: scanned 8 bytes at a time (16 per loop iteration) with SWAR
  ("SIMD within a register") bit tricks that flag quotes, backslashes,
  control characters, non-ASCII bytes and, when enabled, `<`, `>`, `&`.
  A clean string is one bulk copy. `"`/`&` and `<`/`>` differ in a single
  bit each, so both members of a pair are detected by one comparison.
- **Integers**: digits are written two at a time directly into the output
  buffer (no temporary buffer, no copy).
- **Floats**: integral values print as integers. Other values first try a
  short-decimal fast path (`appendShortDecimal`): scale by the largest power
  of ten that keeps the value under 2^51, round, and check with one exact
  division that the decimal converts back to the same float. If it does it
  is provably the shortest round-tripping decimal and is byte-identical to
  `strconv`; otherwise `strconv.AppendFloat` is used. The proof sketch is in
  the function comment; `TestFloatFormatting` checks roughly 3 million
  values, including binade boundaries, against `encoding/json`.
  Trade-off: values that are *not* short decimals (for example the result of
  floating-point computation) pay a few nanoseconds for the failed attempt.
- **Maps**: `map[string]T` for `T` in `any, string, int, int64, float64,
  bool` is iterated natively. Keys are sorted (as `encoding/json` does)
  unless `UnsortedMapKeys` is set; maps with up to 16 entries are
  insertion-sorted in a stack array while iterating, so sorting needs no
  allocation and no second lookup. Other map types use reflection.
- **`any`**: common dynamic types are handled by a type switch; the rest go
  through the cache.
- **`time.Time`**, **`json.RawMessage`**, **`json.Number`** have dedicated
  encoders; other `Marshaler`/`TextMarshaler` types are called through a
  pointer so the value is not copied or boxed, and their output is validated
  and compacted like `encoding/json` does.
- **Cycles**: after 1000 nested pointers/maps/slices the encoder starts
  tracking visited pointers and reports a cycle error, like `encoding/json`.

### Buffer management

`Marshal` must return memory the caller owns. Three strategies were
benchmarked (`BenchmarkBufferStrategy`, results in BENCHMARKS.md):

1. encode into a pooled buffer, then copy into an exact-size allocation
   (chosen);
2. encode into a fresh buffer grown by `append`;
3. encode into a fresh buffer with a size hint.

Strategy 1 always costs exactly one allocation of exactly the output size.
Pooled buffers larger than 4 MiB are dropped rather than retained, and
`sync.Pool` itself releases idle buffers across GC cycles, so memory held by
the pool is bounded. `AppendMarshal` and `Encoder` let callers that already
own a buffer skip the pool and the copy entirely (0 allocations).

## 6. Decoding

- **Single pass.** The decoder reads each byte of input once and writes
  directly into the destination; there is no token stream, tape or
  intermediate tree. (`encoding/json` scans the document twice.)
- **Strings**: the closing quote is found with the same SWAR technique. A
  string without escapes and with valid UTF-8 is converted with one
  allocation and copy, or none with `ZeroCopy`. Escapes and invalid UTF-8
  take a slow path that reproduces `encoding/json`'s replacement rules.
- **Struct fields**: documents are usually written in declaration order, so
  the decoder first compares the key with the field it expects next (one
  length check and memory compare). On a miss it uses a per-type
  open-addressing hash table, then a case-insensitive fallback equal to the
  standard library's folding rules. Keys are never allocated.
- **Numbers**: integers are parsed in one loop with overflow detection.
  Floats use Clinger's exact fast path (mantissa below 2^53, power of ten up
  to 10^22: one correctly rounded multiplication or division) and fall back
  to `strconv.ParseFloat` otherwise, so results are always correctly
  rounded. `float32` reuses the float64 fast path and detects the
  double-rounding case explicitly.
- **Dynamic values (`any`, `map[string]any`, `[]any`)**: members are first
  collected on a reusable scratch stack, then the map or slice is allocated
  once with its final size, which avoids incremental map growth/rehashing
  and slice re-allocation garbage. Short object keys are interned in a
  256-entry direct-mapped cache, removing one allocation per repeated key.
- **Slices** grow geometrically through `reflect.Value.Grow`, which keeps
  the garbage collector's write barriers correct for pointer-containing
  element types; elements are then decoded in place.
- **Errors**: type mismatches are recorded and decoding continues, exactly
  like `encoding/json`; the first one is returned at the end. Syntax errors
  abort immediately.
- **Depth** is limited to 10000 nested containers (same limit as the
  standard library) so hostile input cannot exhaust the stack.

### Zero-copy

`UnmarshalFromString` reads the string's bytes in place (no `[]byte(s)`
copy). Because user code is allowed to modify the slice passed to
`UnmarshalJSON`/`UnmarshalText`, such arguments are copied when the input is
a string, so immutable string memory is never written.

`Options.ZeroCopy` additionally lets decoded strings alias the input. It is
opt-in because it changes ownership rules: with `[]byte` input the caller
must not modify the buffer afterwards, and in both modes a small decoded
string keeps the whole input alive.

## 7. Alternatives considered and rejected

| Alternative | Decision | Reason |
|---|---|---|
| Hand-written SIMD assembly (NEON/AVX2) | Not used | Needs per-architecture assembly, cannot be inlined by the Go compiler, and must be re-audited for every platform. The measured profile (BENCHMARKS.md, profiling section) shows allocation and GC, not byte scanning, dominating decode time, so the expected gain is small relative to the cost. SWAR gives 8-16 bytes per step portably. Go's experimental `simd` package is amd64-only and gated behind `GOEXPERIMENT`. |
| JIT compilation (sonic style) | Not used | Depends on runtime internals and breaks with new Go releases; no benefit on arm64 in our measurements. |
| Code generation (easyjson style) | Not implemented | Requires a build step and generated code in every consumer. It was not benchmarked in this project, so no claim is made about its relative speed. It remains the right tool if a specific hot type needs the last few percent. |
| `go:linkname` to runtime map iteration | Not used | Fragile across Go versions (the map implementation changed in Go 1.24). Typed casts for common map types plus reflection for the rest are used instead. |
| Two-pass decoding (validate first) | Not used | Doubles scanning cost. Consequence: on a syntax error the destination may be partially filled (documented incompatibility). |
| Batching small allocations (arena for boxed numbers/strings) | Not used | Would pin whole chunks while any element is alive, trading throughput for retention surprises. |

## 8. Use of `unsafe`

`unsafe` is what removes `reflect.Value` from the hot path; without it the
design degenerates to `encoding/json`. It is confined to these patterns:

| Pattern | Why it is sound |
|---|---|
| Reading the type and data words of an `any` (`eface`) | Stable interface layout; the same technique `reflect` itself uses. Whether the data word holds the value or a pointer follows the compiler's documented rule (`isDirectIface`), covered by tests with single-pointer structs, maps and arrays. |
| `unsafe.Add(p, offset)` to reach struct fields and slice elements | Offsets and sizes come from `reflect`; pointers always stay inside the object. |
| Reading/writing through `*(*T)(p)` where `T` is the field's own kind | Typed access, so GC write barriers are emitted by the compiler. Memory containing pointers is never copied with raw `memmove`; growth and zeroing of typed memory go through `reflect`. |
| Casting `*map[K]V` to `*map[string]V` when `K` is a string kind | Identical key/element layout and hash function. |
| `[]byte` <-> `string` without copying | Only for read-only use, or under the explicit `ZeroCopy` contract. |

The test suite runs under the race detector (which enables `checkptr`
pointer-arithmetic validation); one violation found that way during
development (reading a string through a slice header) was fixed.

## 9. Concurrency and global state

- Global state is limited to the two codec caches (immutable snapshots
  swapped atomically) and two `sync.Pool`s of scratch state. There are no
  global options.
- Pooled state is reset on reuse and references to user data are cleared
  before it is returned, including after errors.
- `Options` is a plain value; `Encoder`/`Decoder` are single-goroutine
  objects like their standard-library counterparts.

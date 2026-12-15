# Compatibility with encoding/json

`fastjson` targets the behaviour of `encoding/json` (the classic "v1"
semantics, not the experimental `encoding/json/v2`).

## How compatibility is verified

| Test | What it checks against `encoding/json` |
|---|---|
| `TestDifferentialRandom` | 3000 random values of a 95-field struct covering every supported kind, tag option, embedded struct shape and custom marshaler: `Marshal` output must be byte-identical (value and pointer receivers), and decoding the result must give `reflect.DeepEqual` values, for typed and `any` destinations |
| `TestDifferentialDecode` | 226 hand-written documents (valid, edge-case and malformed) decoded into 40 destination types: same value, same error class, and for type errors the same `Value`, `Type`, `Struct` and `Field` |
| `TestDifferentialEncodeEdge` | ~150 edge-case values: nil handling, unsupported types, NaN/Inf, cycles, marshaler errors, `,string`, `omitempty`, shadowed embedded fields |
| `TestFloatFormatting`, `TestFloatParsing` | Number formatting and parsing on millions of values |
| `FuzzUnmarshal`, `FuzzMarshal`, `FuzzGetSet` | Coverage-guided differential fuzzing of decoder, validator, `Compact`, `Indent`, stream decoder and encoder |

## Supported behaviour (same as encoding/json)

- Struct tags: names, `omitempty`, `omitzero` (Go 1.24 rules, including
  `IsZero` methods), `string`, `-`, and `"-,"`.
- Embedded structs and pointers to structs, with Go's field-shadowing and
  ambiguity rules; unexported embedded structs with exported fields.
- All integer and float kinds, `bool`, `string`, pointers, slices, arrays,
  maps (string, integer and `TextMarshaler` keys), interfaces.
- `[]byte` as base64; `json.Number`; `json.RawMessage`; `time.Time`.
- `Marshaler`, `Unmarshaler`, `encoding.TextMarshaler`,
  `encoding.TextUnmarshaler`, including the addressability rule for
  pointer-receiver marshal methods and output validation/compaction.
- Map keys sorted on output; HTML characters and U+2028/U+2029 escaped;
  invalid UTF-8 replaced by U+FFFD in both directions.
- Decoding: case-insensitive field matching with exact match preferred,
  unknown fields ignored, duplicate keys (last one wins), `null` handling per
  kind, existing maps/slices/pointers/structs reused and merged, decoding
  into a non-nil pointer held by an interface, escaped and surrogate-pair
  Unicode, numeric range checks, numbers decoded as `float64` in interfaces
  (or `Number` with `UseNumber`).
- Type mismatches do not stop decoding; the first is returned as
  `*json.UnmarshalTypeError` at the end.
- Limits: nesting depth 10000; cycle detection when encoding.
- `Valid`, `Compact`, `Indent`, `MarshalIndent`, `Encoder`, `Decoder`.

Error types `UnmarshalTypeError`, `InvalidUnmarshalError`,
`UnsupportedTypeError`, `UnsupportedValueError`, `MarshalerError`, and the
types `Number`, `RawMessage`, `Marshaler`, `Unmarshaler` are aliases of the
`encoding/json` types, so `errors.As` and type switches written for the
standard library keep working.

## Intentional differences

| # | Difference | Why | Impact |
|---|---|---|---|
| 1 | Malformed input is reported as `*fastjson.SyntaxError`, not `*json.SyntaxError` | The standard type cannot be constructed with a message outside the standard library | Code doing `errors.As(err, &jsonSyntaxErr)` must switch to the fastjson type. Message wording and `Offset` are close but not guaranteed identical |
| 2 | On a syntax error the destination may already be partially filled | Single-pass decoding (the standard library validates the whole input first) | Do not use a destination after `Unmarshal` returned an error |
| 3 | `UnmarshalTypeError.Offset` may differ; for a top-level `TextUnmarshaler` mismatch `Type` is the value type rather than the pointer type | Not worth the bookkeeping | Cosmetic |
| 4 | Error text of non-syntax hard errors may differ slightly (for example a failing `MarshalText` is reported as "error calling MarshalJSON") | `MarshalerError`'s source field is unexported | Cosmetic |
| 5 | Decoding a JSON array into an existing `[]any` replaces the elements instead of decoding into pointers stored in the old elements | Simplicity; the typed-slice behaviour is preserved | Only visible if the slice was pre-populated with pointers |
| 6 | `Decoder` has no `Token`/`More` API | Out of scope | Use `Decode` in a loop |
| 7 | `Get` returns the first match for duplicate keys and validates only the part of the document it traverses; path keys are compared byte-exactly after unescaping | `Get` is a scanner, not a decoder | Use `Unmarshal` when full validation is required |
| 8 | `Options.ZeroCopy`, `Options.UnsortedMapKeys`, `Options.NoEscapeHTML` | Opt-in speed/compatibility trade-offs | None unless enabled |

Anything else that differs from `encoding/json` is a bug.

## Not supported

- `encoding/json/v2` semantics and options.
- The `Decoder.Token` streaming tokenizer.
- Platforms where `int` is not 32 or 64 bits (none supported by Go today).

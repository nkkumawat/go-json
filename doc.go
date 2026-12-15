// Package fastjson is a high-performance JSON encoder/decoder that is a
// drop-in replacement for the common encoding/json API.
//
// # Quick start
//
//	b, err := fastjson.Marshal(v)          // like json.Marshal
//	err = fastjson.Unmarshal(b, &v)        // like json.Unmarshal
//	ok := fastjson.Valid(b)                // like json.Valid
//	raw, err := fastjson.Get(b, "a", "0")  // extract a field without decoding
//
// The package-level functions produce the same bytes and the same decoded
// values as encoding/json (this is enforced by differential and fuzz tests).
// Struct tags (name, omitempty, omitzero, string, "-"), embedded structs,
// Marshaler/Unmarshaler, TextMarshaler/TextUnmarshaler, time.Time,
// json.Number and json.RawMessage are all supported. Number, RawMessage,
// Marshaler, Unmarshaler and the error types other than SyntaxError are
// aliases of the encoding/json types, so existing code keeps compiling.
//
// # Extra APIs
//
//   - AppendMarshal appends to a caller-owned buffer (zero allocations).
//   - MarshalToString / UnmarshalFromString avoid []byte<->string copies.
//   - Options selects faster, less compatible behaviour: unsorted map keys,
//     no HTML escaping, zero-copy strings, UseNumber, DisallowUnknownFields.
//     Fast is a ready-made preset.
//   - Encoder / Decoder stream values to and from io.Writer / io.Reader.
//   - Get, GetString, GetInt64, GetFloat64, GetBool, Set and Delete work
//     directly on encoded documents.
//
// # How it is fast
//
// For every Go type the package compiles, once, a tree of specialised
// encoder and decoder functions that work on raw memory instead of
// reflect.Value. Decoding is a single pass straight into the destination
// (no token stream, no intermediate tree); strings are scanned eight bytes
// at a time. See docs/ARCHITECTURE.md for details and docs/BENCHMARKS.md
// for measurements.
//
// # Concurrency
//
// All package-level functions and Options methods are safe for concurrent
// use. Encoder and Decoder values are not.
//
// # Differences from encoding/json
//
// See docs/COMPATIBILITY.md. The most visible ones: syntax errors are
// reported as *fastjson.SyntaxError, and when decoding fails with a syntax
// error the destination may already have been partially filled.
package fastjson

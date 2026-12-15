package fastjson

import (
	"encoding/json"
	"strconv"
)

// The following error and helper types are aliases of their encoding/json
// counterparts so that existing errors.As / type-switch code keeps working
// after migration.
type (
	// Marshaler is implemented by types that can marshal themselves to JSON.
	Marshaler = json.Marshaler
	// Unmarshaler is implemented by types that can unmarshal a JSON value.
	Unmarshaler = json.Unmarshaler
	// Number is a JSON number literal.
	Number = json.Number
	// RawMessage is a raw encoded JSON value.
	RawMessage = json.RawMessage

	// UnmarshalTypeError describes a JSON value that was not appropriate
	// for a value of a specific Go type.
	UnmarshalTypeError = json.UnmarshalTypeError
	// InvalidUnmarshalError describes an invalid argument passed to Unmarshal.
	InvalidUnmarshalError = json.InvalidUnmarshalError
	// UnsupportedTypeError is returned by Marshal for unsupported types.
	UnsupportedTypeError = json.UnsupportedTypeError
	// UnsupportedValueError is returned by Marshal for unsupported values.
	UnsupportedValueError = json.UnsupportedValueError
	// MarshalerError wraps an error returned by MarshalJSON or MarshalText.
	MarshalerError = json.MarshalerError
)

// SyntaxError describes malformed JSON input. It is this package's own type
// (encoding/json.SyntaxError cannot be constructed with a message outside
// the standard library).
type SyntaxError struct {
	msg    string
	Offset int64 // byte offset at which the error was detected
	eof    bool  // input ended before the value was complete
}

func (e *SyntaxError) Error() string { return e.msg }

const maxDepth = 10000

func errUnexpectedEOF(off int) *SyntaxError {
	return &SyntaxError{msg: "unexpected end of JSON input", Offset: int64(off), eof: true}
}

func errInvalidChar(c byte, off int, context string) *SyntaxError {
	return &SyntaxError{msg: "invalid character " + quoteChar(c) + " " + context, Offset: int64(off)}
}

func errDepth(off int) *SyntaxError {
	return &SyntaxError{msg: "exceeded max depth", Offset: int64(off)}
}

func quoteChar(c byte) string {
	if c == '\'' {
		return `'\''`
	}
	if c == '"' {
		return `'"'`
	}
	s := strconv.Quote(string(rune(c)))
	return "'" + s[1:len(s)-1] + "'"
}

package fastjson

import (
	"reflect"
	"unsafe"
)

// eface mirrors the runtime layout of an empty interface (any).
type eface struct {
	typ  unsafe.Pointer
	data unsafe.Pointer
}

// sliceHeader mirrors the runtime layout of a slice.
type sliceHeader struct {
	data unsafe.Pointer
	len  int
	cap  int
}

// zeroBase is the address used for empty, non-nil slices.
var zeroBase uintptr

// isDirectIface reports whether values of type t are stored directly in the
// data word of an interface (pointer-shaped types) rather than behind a
// pointer. This mirrors the compiler's rule (cmd/compile/internal/types
// IsDirectIface).
func isDirectIface(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		return true
	case reflect.Struct:
		return t.NumField() == 1 && isDirectIface(t.Field(0).Type)
	case reflect.Array:
		return t.Len() == 1 && isDirectIface(t.Elem())
	}
	return false
}

// b2s converts a byte slice to a string without copying. The caller must
// guarantee that b is not mutated while the string is reachable.
func b2s(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// s2b converts a string to a byte slice without copying. The result must
// never be written to.
func s2b(s string) []byte {
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// unsafeNew allocates a zero value of type t and returns a pointer to it.
func unsafeNew(t reflect.Type) unsafe.Pointer {
	return reflect.New(t).UnsafePointer()
}

// ifaceAt returns the value of type t stored at p, viewed through a *t
// interface. It never copies the pointed-to value.
func ptrIface(t reflect.Type, p unsafe.Pointer) any {
	return reflect.NewAt(t, p).Interface()
}

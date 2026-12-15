package fastjson

import (
	"encoding"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unsafe"
)

func (bl *encBuilder) mapEncoder(t reflect.Type) encFunc {
	kt, et := t.Key(), t.Elem()
	switch kt.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
	default:
		if !kt.Implements(textMarshalerType) {
			return unsupportedEncoder(t)
		}
	}
	if kt.Kind() == reflect.String {
		// Natively iterated fast paths for the most common dynamic maps.
		// A map[K]V with K of string kind has the same layout and hash as
		// map[string]V, so the cast below is sound.
		switch et {
		case reflect.TypeFor[any]():
			return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
				return e.encodeMapStringAny(b, *(*map[string]any)(p))
			}
		case reflect.TypeFor[string]():
			return mapStrEncoder(t, func(e *encodeState, b []byte, v string) ([]byte, error) {
				return appendString(b, v, e.escapeHTML), nil
			})
		case reflect.TypeFor[int]():
			return mapStrEncoder(t, func(e *encodeState, b []byte, v int) ([]byte, error) {
				return appendInt(b, int64(v)), nil
			})
		case reflect.TypeFor[int64]():
			return mapStrEncoder(t, func(e *encodeState, b []byte, v int64) ([]byte, error) {
				return appendInt(b, v), nil
			})
		case reflect.TypeFor[float64]():
			return mapStrEncoder(t, func(e *encodeState, b []byte, v float64) ([]byte, error) {
				return appendFloat(b, v, 64)
			})
		case reflect.TypeFor[bool]():
			return mapStrEncoder(t, func(e *encodeState, b []byte, v bool) ([]byte, error) {
				return strconv.AppendBool(b, v), nil
			})
		}
	}
	elem, _ := bl.build(et, false)
	me := &reflectMapEncoder{t: t, elem: elem, elemSize: et.Size(), valsType: reflect.SliceOf(et)}
	return me.encode
}

func (e *encodeState) encodeMapStringAny(b []byte, m map[string]any) ([]byte, error) {
	if m == nil {
		return append(b, "null"...), nil
	}
	e.ptrLevel++
	var key unsafe.Pointer
	if e.ptrLevel > startDetectingCyclesAfter {
		key = *(*unsafe.Pointer)(unsafe.Pointer(&m))
		if err := e.enterCycle(key, -1, reflect.TypeOf(m)); err != nil {
			return b, err
		}
	}
	b = append(b, '{')
	var err error
	if e.unsorted || len(m) < 2 {
		first := true
		for k, v := range m {
			if !first {
				b = append(b, ',')
			}
			first = false
			b = appendString(b, k, e.escapeHTML)
			b = append(b, ':')
			if b, err = e.encodeAny(b, v); err != nil {
				return b, err
			}
		}
	} else {
		base := len(e.kvs)
		for k, v := range m {
			e.kvs = append(e.kvs, strAny{k, v})
		}
		n := len(e.kvs) - base
		kvs := e.kvs[base:]
		if n <= smallMapSize {
			for i := 1; i < n; i++ {
				for j := i; j > 0 && kvs[j-1].k > kvs[j].k; j-- {
					kvs[j-1], kvs[j] = kvs[j], kvs[j-1]
				}
			}
		} else {
			slices.SortFunc(kvs, func(a, b strAny) int { return strings.Compare(a.k, b.k) })
		}
		for i := range kvs {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendString(b, kvs[i].k, e.escapeHTML)
			b = append(b, ':')
			if b, err = e.encodeAny(b, kvs[i].v); err != nil {
				return b, err
			}
		}
		// Nested maps may have grown (reallocated) the stack; clear our
		// segment in the current backing array so no values stay pinned.
		clear(e.kvs[base : base+n])
		e.kvs = e.kvs[:base]
	}
	if e.ptrLevel > startDetectingCyclesAfter {
		e.leaveCycle(key, -1)
	}
	e.ptrLevel--
	return append(b, '}'), nil
}

type strKV[V any] struct {
	k string
	v V
}

// smallMapSize is the largest map sorted on the goroutine stack.
const smallMapSize = 16

// mapStrEncoder builds an encoder for string-keyed maps whose element type
// is exactly V, iterating the map natively (no reflection).
func mapStrEncoder[V any](t reflect.Type, appendV func(e *encodeState, b []byte, v V) ([]byte, error)) encFunc {
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		m := *(*map[string]V)(p)
		if m == nil {
			return append(b, "null"...), nil
		}
		b = append(b, '{')
		var err error
		n := len(m)
		switch {
		case e.unsorted || n < 2:
			first := true
			for k, v := range m {
				if !first {
					b = append(b, ',')
				}
				first = false
				b = appendString(b, k, e.escapeHTML)
				b = append(b, ':')
				if b, err = appendV(e, b, v); err != nil {
					return b, err
				}
			}
		case n <= smallMapSize:
			// Small maps (the common case): gather the members into a
			// stack array while iterating and insertion-sort them, so
			// there is neither a heap allocation nor a second lookup.
			var buf [smallMapSize]strKV[V]
			i := 0
			for k, v := range m {
				if i == len(buf) {
					break
				}
				j := i
				for j > 0 && buf[j-1].k > k {
					buf[j] = buf[j-1]
					j--
				}
				buf[j] = strKV[V]{k, v}
				i++
			}
			for j := 0; j < i; j++ {
				if j > 0 {
					b = append(b, ',')
				}
				b = appendString(b, buf[j].k, e.escapeHTML)
				b = append(b, ':')
				if b, err = appendV(e, b, buf[j].v); err != nil {
					return b, err
				}
			}
		default:
			base := len(e.keys)
			for k := range m {
				e.keys = append(e.keys, k)
			}
			keys := e.keys[base:]
			slices.Sort(keys)
			for i, k := range keys {
				if i > 0 {
					b = append(b, ',')
				}
				b = appendString(b, k, e.escapeHTML)
				b = append(b, ':')
				if b, err = appendV(e, b, m[k]); err != nil {
					return b, err
				}
			}
			clear(keys)
			e.keys = e.keys[:base]
		}
		return append(b, '}'), nil
	}
}

// reflectMapEncoder handles every other map type through reflection.
type reflectMapEncoder struct {
	t        reflect.Type
	elem     encFunc
	elemSize uintptr
	valsType reflect.Type
}

func resolveKeyName(k reflect.Value) (string, error) {
	if k.Kind() == reflect.String {
		return k.String(), nil
	}
	if tm, ok := k.Interface().(encoding.TextMarshaler); ok {
		if k.Kind() == reflect.Pointer && k.IsNil() {
			return "", nil
		}
		buf, err := tm.MarshalText()
		return string(buf), err
	}
	switch k.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(k.Uint(), 10), nil
	}
	return "", fmt.Errorf("json: unexpected map key type %s", k.Type())
}

func (me *reflectMapEncoder) encode(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	mv := reflect.NewAt(me.t, p).Elem()
	if mv.IsNil() {
		return append(b, "null"...), nil
	}
	e.ptrLevel++
	key := mv.UnsafePointer()
	if e.ptrLevel > startDetectingCyclesAfter {
		if err := e.enterCycle(key, -1, me.t); err != nil {
			return b, err
		}
	}
	n := mv.Len()
	b = append(b, '{')
	if n > 0 {
		// Copy the values into an addressable array so element encoders
		// can work on raw pointers.
		vals := reflect.MakeSlice(me.valsType, n, n)
		valsPtr := vals.UnsafePointer()
		base := len(e.rkvs)
		iter := mv.MapRange()
		for i := 0; iter.Next() && i < n; i++ {
			ks, err := resolveKeyName(iter.Key())
			if err != nil {
				return b, fmt.Errorf("json: encoding error for type %q: %q", me.t.String(), err.Error())
			}
			vals.Index(i).SetIterValue(iter)
			e.rkvs = append(e.rkvs, reflKey{ks, i})
		}
		kvs := e.rkvs[base:]
		cnt := len(kvs)
		if !e.unsorted {
			slices.SortFunc(kvs, func(a, b reflKey) int { return strings.Compare(a.ks, b.ks) })
		}
		var err error
		for i := range kvs {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendString(b, kvs[i].ks, e.escapeHTML)
			b = append(b, ':')
			if b, err = me.elem(e, b, unsafe.Add(valsPtr, uintptr(kvs[i].idx)*me.elemSize)); err != nil {
				return b, err
			}
		}
		clear(e.rkvs[base : base+cnt])
		e.rkvs = e.rkvs[:base]
	}
	if e.ptrLevel > startDetectingCyclesAfter {
		e.leaveCycle(key, -1)
	}
	e.ptrLevel--
	return append(b, '}'), nil
}

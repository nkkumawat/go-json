package fastjson

import (
	"encoding/base64"
	"reflect"
	"unsafe"
)

// Emptiness opcodes for omitempty.
const (
	emNone  uint8 = iota
	emLen         // slice of length zero
	emStr         // empty string
	emWord1       // 1-byte integer / bool is zero
	emWord2
	emWord4
	emWord8
	emPtr // pointer, map-less nil check, interface (first word nil)
	emF32
	emF64
	emFunc  // call omit func
	emNever // statically never empty
	emAlways
)

type encField struct {
	key     string // `"name":`
	keyHTML string // same, HTML-escaped
	offset  uintptr
	steps   []ptrStep
	op      uint8
	empty   uint8
	fn      encFunc
	omit    func(p unsafe.Pointer) bool
}

type structEncoder struct {
	fields []encField
}

func (bl *encBuilder) structEncoder(t reflect.Type, addr bool) encFunc {
	fields := typeFields(t)
	se := &structEncoder{fields: make([]encField, len(fields))}
	for i := range fields {
		f := &fields[i]
		ef := &se.fields[i]
		ef.key = string(appendString(nil, f.name, false)) + ":"
		ef.keyHTML = string(appendString(nil, f.name, true)) + ":"
		ef.offset = f.offset
		ef.steps = f.steps
		// A field reached through an embedded pointer is addressable.
		faddr := addr || len(f.steps) > 0
		if f.quoted {
			ef.fn, ef.op = bl.quotedEncoder(f.typ, faddr)
		} else {
			ef.fn, ef.op = bl.build(f.typ, faddr)
		}
		ef.empty = emNone
		if f.omitEmpty && !f.omitZero {
			ef.empty, ef.omit = emptyOp(f.typ)
		} else if f.omitZero {
			zero := zeroFunc(f.typ)
			if f.omitEmpty {
				op, fn := emptyOp(f.typ)
				ef.omit = func(p unsafe.Pointer) bool { return isEmptyOp(op, fn, p) || zero(p) }
			} else {
				ef.omit = zero
			}
			ef.empty = emFunc
		}
	}
	return se.encode
}

func emptyOp(t reflect.Type) (uint8, func(unsafe.Pointer) bool) {
	switch t.Kind() {
	case reflect.String:
		return emStr, nil
	case reflect.Slice:
		return emLen, nil
	case reflect.Array:
		if t.Len() == 0 {
			return emAlways, nil
		}
		return emNone, nil
	case reflect.Map:
		return emFunc, func(p unsafe.Pointer) bool { return reflect.NewAt(t, p).Elem().Len() == 0 }
	case reflect.Bool, reflect.Int8, reflect.Uint8:
		return emWord1, nil
	case reflect.Int16, reflect.Uint16:
		return emWord2, nil
	case reflect.Int32, reflect.Uint32:
		return emWord4, nil
	case reflect.Int64, reflect.Uint64:
		return emWord8, nil
	case reflect.Int, reflect.Uint, reflect.Uintptr:
		if t.Size() == 4 {
			return emWord4, nil
		}
		return emWord8, nil
	case reflect.Float32:
		return emF32, nil
	case reflect.Float64:
		return emF64, nil
	case reflect.Interface, reflect.Pointer:
		return emPtr, nil
	}
	return emNone, nil
}

func isEmptyOp(op uint8, fn func(unsafe.Pointer) bool, p unsafe.Pointer) bool {
	switch op {
	case emLen:
		return (*sliceHeader)(p).len == 0
	case emStr:
		return len(*(*string)(p)) == 0
	case emWord1:
		return *(*uint8)(p) == 0
	case emWord2:
		return *(*uint16)(p) == 0
	case emWord4:
		return *(*uint32)(p) == 0
	case emWord8:
		return *(*uint64)(p) == 0
	case emPtr:
		return *(*unsafe.Pointer)(p) == nil
	case emF32:
		return *(*float32)(p) == 0
	case emF64:
		return *(*float64)(p) == 0
	case emFunc:
		return fn(p)
	case emAlways:
		return true
	}
	return false
}

type isZeroer interface{ IsZero() bool }

var isZeroerType = reflect.TypeFor[isZeroer]()

// zeroFunc implements the omitzero rules of encoding/json (Go 1.24+).
func zeroFunc(t reflect.Type) func(unsafe.Pointer) bool {
	switch {
	case t.Kind() == reflect.Interface && t.Implements(isZeroerType):
		return func(p unsafe.Pointer) bool {
			v := reflect.NewAt(t, p).Elem()
			return v.IsNil() || (v.Elem().Kind() == reflect.Pointer && v.Elem().IsNil()) ||
				v.Interface().(isZeroer).IsZero()
		}
	case t.Kind() == reflect.Pointer && t.Implements(isZeroerType):
		return func(p unsafe.Pointer) bool {
			ptr := *(*unsafe.Pointer)(p)
			return ptr == nil || ptrIface(t.Elem(), ptr).(isZeroer).IsZero()
		}
	case t.Implements(isZeroerType) || reflect.PointerTo(t).Implements(isZeroerType):
		return func(p unsafe.Pointer) bool {
			return ptrIface(t, p).(isZeroer).IsZero()
		}
	}
	return func(p unsafe.Pointer) bool { return reflect.NewAt(t, p).Elem().IsZero() }
}

func (se *structEncoder) encode(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	b = append(b, '{')
	var err error
	html := e.escapeHTML
fieldLoop:
	for i := range se.fields {
		f := &se.fields[i]
		fp := p
		if f.steps != nil {
			for j := range f.steps {
				fp = *(*unsafe.Pointer)(unsafe.Add(fp, f.steps[j].offset))
				if fp == nil {
					continue fieldLoop
				}
			}
		}
		fp = unsafe.Add(fp, f.offset)
		if f.empty != emNone && isEmptyOp(f.empty, f.omit, fp) {
			continue
		}
		if html {
			b = append(b, f.keyHTML...)
		} else {
			b = append(b, f.key...)
		}
		switch f.op {
		case opString:
			b = appendString(b, *(*string)(fp), html)
		case opInt:
			b = appendInt(b, int64(*(*int)(fp)))
		case opInt64:
			b = appendInt(b, *(*int64)(fp))
		case opInt32:
			b = appendInt(b, int64(*(*int32)(fp)))
		case opBool:
			if *(*bool)(fp) {
				b = append(b, "true"...)
			} else {
				b = append(b, "false"...)
			}
		case opFloat64:
			if b, err = appendFloat(b, *(*float64)(fp), 64); err != nil {
				return b, err
			}
		default:
			if b, err = f.fn(e, b, fp); err != nil {
				return b, err
			}
		}
		b = append(b, ',')
	}
	if b[len(b)-1] == ',' {
		b[len(b)-1] = '}'
		return b, nil
	}
	return append(b, '}'), nil
}

// quotedEncoder implements the `,string` tag option. It falls back to the
// regular encoder when the option does not apply to t.
func (bl *encBuilder) quotedEncoder(t reflect.Type, addr bool) (encFunc, uint8) {
	if t.Kind() == reflect.Pointer && t.Name() == "" {
		elem, ok := bl.quotedValue(t.Elem(), true)
		if !ok {
			return bl.build(t, addr)
		}
		return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
			ptr := *(*unsafe.Pointer)(p)
			if ptr == nil {
				return append(b, "null"...), nil
			}
			return elem(e, b, ptr)
		}, opNone
	}
	if fn, ok := bl.quotedValue(t, addr); ok {
		return fn, opNone
	}
	return bl.build(t, addr)
}

func (bl *encBuilder) quotedValue(t reflect.Type, addr bool) (encFunc, bool) {
	fn, op := bl.build(t, addr)
	switch {
	case op == opString:
		return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
			e.scratch = appendString(e.scratch[:0], *(*string)(p), e.escapeHTML)
			return appendStringBytes(b, e.scratch, e.escapeHTML), nil
		}, true
	case op != opNone || t == numberType:
		return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
			b = append(b, '"')
			b, err := fn(e, b, p)
			return append(b, '"'), err
		}, true
	}
	return nil, false
}

func encodeByteSlice(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	s := *(*[]byte)(p)
	if s == nil {
		return append(b, "null"...), nil
	}
	b = append(b, '"')
	b = base64.StdEncoding.AppendEncode(b, s)
	return append(b, '"'), nil
}

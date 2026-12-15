package fastjson

import (
	"encoding"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// encFunc appends the JSON encoding of the value stored at p to b.
// The buffer is threaded through arguments and results (rather than stored
// in the state) so that it stays in registers across the hot path.
type encFunc func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error)

// Primitive opcodes: struct and slice encoders dispatch on these inline
// instead of making an indirect call per field.
const (
	opNone uint8 = iota
	opString
	opInt
	opInt8
	opInt16
	opInt32
	opInt64
	opUint
	opUint8
	opUint16
	opUint32
	opUint64
	opUintptr
	opFloat32
	opFloat64
	opBool
)

type cycleKey struct {
	p unsafe.Pointer
	n int
}

const startDetectingCyclesAfter = 1000

// encodeState carries per-call options and reusable scratch space.
type encodeState struct {
	escapeHTML bool
	unsorted   bool
	ptrLevel   uint
	ptrSeen    map[cycleKey]struct{}
	slot       unsafe.Pointer // home for pointer-shaped interface payloads
	buf        []byte         // pooled output buffer (Marshal)
	scratch    []byte
	kvs        []strAny  // sort scratch stack for map[string]any
	keys       []string  // sort scratch stack for other string-keyed maps
	rkvs       []reflKey // sort scratch stack for reflect-based maps
}

type strAny struct {
	k string
	v any
}

type reflKey struct {
	ks  string
	idx int
}

// maxPooledBuf bounds the size of buffers retained by the encoder pool so a
// single huge document cannot pin memory indefinitely.
const maxPooledBuf = 4 << 20

var encPool = sync.Pool{New: func() any { return &encodeState{buf: make([]byte, 0, 1024)} }}

func getEncodeState(o Options) *encodeState {
	e := encPool.Get().(*encodeState)
	e.escapeHTML = !o.NoEscapeHTML
	e.unsorted = o.UnsortedMapKeys
	e.ptrLevel = 0
	return e
}

func putEncodeState(e *encodeState) {
	e.slot = nil
	if len(e.ptrSeen) > 0 {
		clear(e.ptrSeen)
	}
	// Scratch stacks are always cleared and truncated by their users on
	// success; after an error they may hold stale references.
	if len(e.kvs) > 0 || len(e.keys) > 0 || len(e.rkvs) > 0 {
		clear(e.kvs[:cap(e.kvs)])
		clear(e.keys[:cap(e.keys)])
		clear(e.rkvs[:cap(e.rkvs)])
		e.kvs, e.keys, e.rkvs = e.kvs[:0], e.keys[:0], e.rkvs[:0]
	}
	if cap(e.buf) > maxPooledBuf {
		e.buf = nil
	}
	encPool.Put(e)
}

func (e *encodeState) enterCycle(p unsafe.Pointer, n int, t reflect.Type) error {
	k := cycleKey{p, n}
	if _, ok := e.ptrSeen[k]; ok {
		return &UnsupportedValueError{Value: reflect.Zero(t), Str: fmt.Sprintf("encountered a cycle via %s", t)}
	}
	if e.ptrSeen == nil {
		e.ptrSeen = make(map[cycleKey]struct{})
	}
	e.ptrSeen[k] = struct{}{}
	return nil
}

func (e *encodeState) leaveCycle(p unsafe.Pointer, n int) {
	delete(e.ptrSeen, cycleKey{p, n})
}

// ---------------------------------------------------------------------------
// Encoder cache

type encKey struct {
	t    reflect.Type
	addr bool
}

type encEntry struct {
	fn encFunc
	op uint8
}

type topEncoder struct {
	fn     encFunc
	direct bool // value lives in the interface data word itself
}

var (
	encMu    sync.Mutex
	encBuilt = map[encKey]*encEntry{} // guarded by encMu
	// encTop maps the runtime type pointer of a value passed as `any` to
	// its encoder. It is a copy-on-write map: reads are lock-free. Its size
	// is bounded by the number of distinct types the program marshals.
	encTop atomic.Pointer[map[unsafe.Pointer]*topEncoder]
)

func lookupTopEncoder(typ unsafe.Pointer, v any) *topEncoder {
	if m := encTop.Load(); m != nil {
		if te, ok := (*m)[typ]; ok {
			return te
		}
	}
	return buildTopEncoder(typ, reflect.TypeOf(v))
}

func buildTopEncoder(typ unsafe.Pointer, t reflect.Type) *topEncoder {
	encMu.Lock()
	defer encMu.Unlock()
	bl := &encBuilder{pending: map[encKey]*encEntry{}}
	fn, _ := bl.build(t, false)
	for k, ent := range bl.pending {
		encBuilt[k] = ent
	}
	te := &topEncoder{fn: fn, direct: isDirectIface(t)}
	old := encTop.Load()
	var m map[unsafe.Pointer]*topEncoder
	if old == nil {
		m = make(map[unsafe.Pointer]*topEncoder, 1)
	} else {
		m = make(map[unsafe.Pointer]*topEncoder, len(*old)+1)
		for k, v := range *old {
			m[k] = v
		}
	}
	m[typ] = te
	encTop.Store(&m)
	return te
}

type encBuilder struct {
	pending map[encKey]*encEntry
}

var (
	marshalerType     = reflect.TypeFor[Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	timeType          = reflect.TypeFor[time.Time]()
	numberType        = reflect.TypeFor[Number]()
	rawMessageType    = reflect.TypeFor[RawMessage]()
)

// build returns the encoder for t. addr reports whether values reaching the
// encoder are addressable in the encoding/json sense, which decides whether
// pointer-receiver MarshalJSON/MarshalText methods are used.
func (bl *encBuilder) build(t reflect.Type, addr bool) (encFunc, uint8) {
	k := encKey{t, addr}
	if ent, ok := encBuilt[k]; ok {
		return ent.fn, ent.op
	}
	if ent, ok := bl.pending[k]; ok {
		if ent.fn != nil {
			return ent.fn, ent.op
		}
		// Recursive type: bind late.
		return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
			return ent.fn(e, b, p)
		}, opNone
	}
	ent := &encEntry{}
	bl.pending[k] = ent
	ent.fn, ent.op = bl.construct(t, addr)
	return ent.fn, ent.op
}

func (bl *encBuilder) construct(t reflect.Type, addr bool) (encFunc, uint8) {
	switch t {
	case timeType:
		return encodeTime, opNone
	case rawMessageType:
		return encodeRawMessage, opNone
	}
	kind := t.Kind()
	if kind != reflect.Pointer && addr && reflect.PointerTo(t).Implements(marshalerType) {
		return marshalerEncoder(t), opNone
	}
	if t.Implements(marshalerType) {
		return marshalerEncoder(t), opNone
	}
	if kind != reflect.Pointer && addr && reflect.PointerTo(t).Implements(textMarshalerType) {
		return textMarshalerEncoder(t), opNone
	}
	if t.Implements(textMarshalerType) {
		return textMarshalerEncoder(t), opNone
	}

	switch kind {
	case reflect.Bool:
		return encodeBool, opBool
	case reflect.Int:
		return encodeInt, opInt
	case reflect.Int8:
		return encodeInt8, opInt8
	case reflect.Int16:
		return encodeInt16, opInt16
	case reflect.Int32:
		return encodeInt32, opInt32
	case reflect.Int64:
		return encodeInt64, opInt64
	case reflect.Uint:
		return encodeUint, opUint
	case reflect.Uint8:
		return encodeUint8, opUint8
	case reflect.Uint16:
		return encodeUint16, opUint16
	case reflect.Uint32:
		return encodeUint32, opUint32
	case reflect.Uint64:
		return encodeUint64, opUint64
	case reflect.Uintptr:
		return encodeUintptr, opUintptr
	case reflect.Float32:
		return encodeFloat32, opFloat32
	case reflect.Float64:
		return encodeFloat64, opFloat64
	case reflect.String:
		if t == numberType {
			return encodeNumber, opNone
		}
		return encodeString, opString
	case reflect.Interface:
		if t.NumMethod() == 0 {
			return encodeEface, opNone
		}
		return ifaceEncoder(t), opNone
	case reflect.Struct:
		return bl.structEncoder(t, addr), opNone
	case reflect.Map:
		return bl.mapEncoder(t), opNone
	case reflect.Slice:
		return bl.sliceEncoder(t), opNone
	case reflect.Array:
		return bl.arrayEncoder(t, addr), opNone
	case reflect.Pointer:
		return bl.ptrEncoder(t), opNone
	}
	return unsupportedEncoder(t), opNone
}

func unsupportedEncoder(t reflect.Type) encFunc {
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		return b, &UnsupportedTypeError{Type: t}
	}
}

// ---------------------------------------------------------------------------
// Primitive encoders

func encodeBool(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	if *(*bool)(p) {
		return append(b, "true"...), nil
	}
	return append(b, "false"...), nil
}

func encodeInt(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendInt(b, int64(*(*int)(p))), nil
}
func encodeInt8(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendInt(b, int64(*(*int8)(p))), nil
}
func encodeInt16(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendInt(b, int64(*(*int16)(p))), nil
}
func encodeInt32(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendInt(b, int64(*(*int32)(p))), nil
}
func encodeInt64(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendInt(b, *(*int64)(p)), nil
}
func encodeUint(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, uint64(*(*uint)(p))), nil
}
func encodeUint8(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, uint64(*(*uint8)(p))), nil
}
func encodeUint16(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, uint64(*(*uint16)(p))), nil
}
func encodeUint32(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, uint64(*(*uint32)(p))), nil
}
func encodeUint64(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, *(*uint64)(p)), nil
}
func encodeUintptr(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendUint(b, uint64(*(*uintptr)(p))), nil
}
func encodeFloat32(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendFloat(b, float64(*(*float32)(p)), 32)
}
func encodeFloat64(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendFloat(b, *(*float64)(p), 64)
}
func encodeString(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendString(b, *(*string)(p), e.escapeHTML), nil
}

func isValidNumber(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if c != '-' && !isDigit(c) {
		return false
	}
	i, err := skipNumber(s2b(s), 0)
	return err == nil && i == len(s)
}

func appendNumber(b []byte, s string) ([]byte, error) {
	if s == "" {
		return append(b, '0'), nil
	}
	if !isValidNumber(s) {
		return b, fmt.Errorf("json: invalid number literal %q", s)
	}
	return append(b, s...), nil
}

func encodeNumber(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return appendNumber(b, *(*string)(p))
}

func encodeTime(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	n := len(b)
	b = append(b, '"')
	b, err := (*time.Time)(p).AppendText(b)
	if err != nil {
		// Defer to MarshalJSON for the exact standard error.
		_, err = (*time.Time)(p).MarshalJSON()
		if err == nil {
			err = fmt.Errorf("json: cannot marshal time")
		}
		return b[:n], &MarshalerError{Type: timeType, Err: err}
	}
	return append(b, '"'), nil
}

func encodeRawMessage(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	raw := *(*[]byte)(p)
	if raw == nil {
		return append(b, "null"...), nil
	}
	b, err := appendCompact(b, raw, e.escapeHTML)
	if err != nil {
		return b, &MarshalerError{Type: rawMessageType, Err: err}
	}
	return b, nil
}

// ---------------------------------------------------------------------------
// Marshaler / TextMarshaler

func marshalerOf(t reflect.Type, p unsafe.Pointer) (m any, isNil bool) {
	switch t.Kind() {
	case reflect.Pointer:
		ptr := *(*unsafe.Pointer)(p)
		if ptr == nil {
			return nil, true
		}
		return ptrIface(t.Elem(), ptr), false
	case reflect.Interface:
		v := reflect.NewAt(t, p).Elem()
		if v.IsNil() {
			return nil, true
		}
		return v.Interface(), false
	}
	// Calling through *T never copies the value and its method set is a
	// superset of T's.
	return ptrIface(t, p), false
}

func marshalerEncoder(t reflect.Type) encFunc {
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		v, isNil := marshalerOf(t, p)
		if isNil {
			return append(b, "null"...), nil
		}
		m, ok := v.(Marshaler)
		if !ok {
			return append(b, "null"...), nil
		}
		out, err := m.MarshalJSON()
		if err == nil {
			b, err = appendCompact(b, out, e.escapeHTML)
		}
		if err != nil {
			return b, &MarshalerError{Type: t, Err: err}
		}
		return b, nil
	}
}

func textMarshalerEncoder(t reflect.Type) encFunc {
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		v, isNil := marshalerOf(t, p)
		if isNil {
			return append(b, "null"...), nil
		}
		m, ok := v.(encoding.TextMarshaler)
		if !ok {
			return append(b, "null"...), nil
		}
		out, err := m.MarshalText()
		if err != nil {
			return b, &MarshalerError{Type: t, Err: err}
		}
		return appendStringBytes(b, out, e.escapeHTML), nil
	}
}

// ---------------------------------------------------------------------------
// Interfaces

func encodeEface(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
	return e.encodeAny(b, *(*any)(p))
}

func ifaceEncoder(t reflect.Type) encFunc {
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		v := reflect.NewAt(t, p).Elem()
		if v.IsNil() {
			return append(b, "null"...), nil
		}
		return e.encodeAny(b, v.Elem().Interface())
	}
}

// encodeAny encodes a dynamically typed value. Common dynamic types are
// handled inline; everything else goes through the per-type encoder cache.
func (e *encodeState) encodeAny(b []byte, v any) ([]byte, error) {
	switch x := v.(type) {
	case nil:
		return append(b, "null"...), nil
	case string:
		return appendString(b, x, e.escapeHTML), nil
	case float64:
		return appendFloat(b, x, 64)
	case bool:
		if x {
			return append(b, "true"...), nil
		}
		return append(b, "false"...), nil
	case int:
		return appendInt(b, int64(x)), nil
	case int64:
		return appendInt(b, x), nil
	case map[string]any:
		return e.encodeMapStringAny(b, x)
	case []any:
		return e.encodeAnySlice(b, x)
	}
	ef := (*eface)(unsafe.Pointer(&v))
	te := lookupTopEncoder(ef.typ, v)
	if te.direct {
		// Pointer-shaped values live in the interface word itself. Park
		// the word in the state so the encoder can address it; every
		// encoder reads its operand before recursing, so reuse is safe.
		e.slot = ef.data
		return te.fn(e, b, unsafe.Pointer(&e.slot))
	}
	return te.fn(e, b, ef.data)
}

func (e *encodeState) encodeAnySlice(b []byte, s []any) ([]byte, error) {
	if s == nil {
		return append(b, "null"...), nil
	}
	e.ptrLevel++
	var key unsafe.Pointer
	if e.ptrLevel > startDetectingCyclesAfter {
		key = unsafe.Pointer(unsafe.SliceData(s))
		if err := e.enterCycle(key, len(s), reflect.TypeOf(s)); err != nil {
			return b, err
		}
	}
	b = append(b, '[')
	var err error
	for i := range s {
		if i > 0 {
			b = append(b, ',')
		}
		if b, err = e.encodeAny(b, s[i]); err != nil {
			return b, err
		}
	}
	if e.ptrLevel > startDetectingCyclesAfter {
		e.leaveCycle(key, len(s))
	}
	e.ptrLevel--
	return append(b, ']'), nil
}

// ---------------------------------------------------------------------------
// Pointers, slices, arrays

func (bl *encBuilder) ptrEncoder(t reflect.Type) encFunc {
	elem, _ := bl.build(t.Elem(), true)
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		ptr := *(*unsafe.Pointer)(p)
		if ptr == nil {
			return append(b, "null"...), nil
		}
		e.ptrLevel++
		if e.ptrLevel > startDetectingCyclesAfter {
			if err := e.enterCycle(ptr, -1, t); err != nil {
				return b, err
			}
			b, err := elem(e, b, ptr)
			e.leaveCycle(ptr, -1)
			e.ptrLevel--
			return b, err
		}
		b, err := elem(e, b, ptr)
		e.ptrLevel--
		return b, err
	}
}

func (bl *encBuilder) sliceEncoder(t reflect.Type) encFunc {
	et := t.Elem()
	if et.Kind() == reflect.Uint8 {
		pt := reflect.PointerTo(et)
		if !pt.Implements(marshalerType) && !pt.Implements(textMarshalerType) {
			return encodeByteSlice
		}
	}
	elem, op := bl.build(et, true)
	size := et.Size()
	if op == opString {
		return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
			s := *(*[]string)(p)
			if s == nil {
				return append(b, "null"...), nil
			}
			b = append(b, '[')
			for i := range s {
				if i > 0 {
					b = append(b, ',')
				}
				b = appendString(b, s[i], e.escapeHTML)
			}
			return append(b, ']'), nil
		}
	}
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		h := (*sliceHeader)(p)
		data, n := h.data, h.len
		if data == nil {
			return append(b, "null"...), nil
		}
		e.ptrLevel++
		if e.ptrLevel > startDetectingCyclesAfter {
			if err := e.enterCycle(data, n, t); err != nil {
				return b, err
			}
		}
		b = append(b, '[')
		var err error
		for i := 0; i < n; i++ {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = elem(e, b, unsafe.Add(data, uintptr(i)*size)); err != nil {
				return b, err
			}
		}
		if e.ptrLevel > startDetectingCyclesAfter {
			e.leaveCycle(data, n)
		}
		e.ptrLevel--
		return append(b, ']'), nil
	}
}

func (bl *encBuilder) arrayEncoder(t reflect.Type, addr bool) encFunc {
	elem, _ := bl.build(t.Elem(), addr)
	size := t.Elem().Size()
	n := t.Len()
	return func(e *encodeState, b []byte, p unsafe.Pointer) ([]byte, error) {
		b = append(b, '[')
		var err error
		for i := 0; i < n; i++ {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = elem(e, b, unsafe.Add(p, uintptr(i)*size)); err != nil {
				return b, err
			}
		}
		return append(b, ']'), nil
	}
}

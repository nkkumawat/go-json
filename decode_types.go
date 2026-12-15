package fastjson

import (
	"bytes"
	"encoding"
	"encoding/base64"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Decoder cache

type decEntry struct {
	fn decFunc
	op uint8
}

type topDecoder struct {
	fn  decFunc
	typ reflect.Type // the pointer type passed to Unmarshal
}

var (
	decMu    sync.Mutex
	decBuilt = map[reflect.Type]*decEntry{} // guarded by decMu
	// decTop maps the runtime type pointer of the *T passed to Unmarshal
	// to the decoder for T. Copy-on-write; bounded by the number of
	// distinct destination types used by the program.
	decTop atomic.Pointer[map[unsafe.Pointer]*topDecoder]
)

func lookupTopDecoder(typ unsafe.Pointer, v any) (*topDecoder, error) {
	if m := decTop.Load(); m != nil {
		if td, ok := (*m)[typ]; ok {
			return td, nil
		}
	}
	t := reflect.TypeOf(v)
	if t == nil || t.Kind() != reflect.Pointer {
		return nil, &InvalidUnmarshalError{Type: t}
	}
	return buildTopDecoder(typ, t), nil
}

func buildTopDecoder(typ unsafe.Pointer, t reflect.Type) *topDecoder {
	decMu.Lock()
	defer decMu.Unlock()
	bl := &decBuilder{pending: map[reflect.Type]*decEntry{}}
	fn, _ := bl.build(t.Elem())
	for k, ent := range bl.pending {
		decBuilt[k] = ent
	}
	td := &topDecoder{fn: fn, typ: t}
	old := decTop.Load()
	var m map[unsafe.Pointer]*topDecoder
	if old == nil {
		m = make(map[unsafe.Pointer]*topDecoder, 1)
	} else {
		m = make(map[unsafe.Pointer]*topDecoder, len(*old)+1)
		for k, v := range *old {
			m[k] = v
		}
	}
	m[typ] = td
	decTop.Store(&m)
	return td
}

// decoderForPtr returns the decoder for the element type of the pointer v.
func decoderForPtr(v any) decFunc {
	td, _ := lookupTopDecoder((*eface)(unsafe.Pointer(&v)).typ, v)
	return td.fn
}

type decBuilder struct {
	pending map[reflect.Type]*decEntry
}

var (
	unmarshalerType     = reflect.TypeFor[Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	anyType             = reflect.TypeFor[any]()
	float64Type         = reflect.TypeFor[float64]()
	stringType          = reflect.TypeFor[string]()
)

func (bl *decBuilder) build(t reflect.Type) (decFunc, uint8) {
	if ent, ok := decBuilt[t]; ok {
		return ent.fn, ent.op
	}
	if ent, ok := bl.pending[t]; ok {
		if ent.fn != nil {
			return ent.fn, ent.op
		}
		return func(d *decodeState, p unsafe.Pointer) error { return ent.fn(d, p) }, opNone
	}
	ent := &decEntry{}
	bl.pending[t] = ent
	ent.fn, ent.op = bl.construct(t)
	return ent.fn, ent.op
}

func (bl *decBuilder) construct(t reflect.Type) (decFunc, uint8) {
	kind := t.Kind()
	if t == timeType {
		return decodeTime, opNone
	}
	if kind != reflect.Pointer && t.Name() != "" {
		pt := reflect.PointerTo(t)
		if pt.Implements(unmarshalerType) {
			return unmarshalerDecoder(t), opNone
		}
		if pt.Implements(textUnmarshalerType) {
			return textUnmarshalerDecoder(t), opNone
		}
	}
	switch kind {
	case reflect.Bool:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decBool(p, t) }, opBool
	case reflect.Int:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decInt(p, t) }, opInt
	case reflect.Int8:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decInt8(p, t) }, opInt8
	case reflect.Int16:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decInt16(p, t) }, opInt16
	case reflect.Int32:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decInt32(p, t) }, opInt32
	case reflect.Int64:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decInt64(p, t) }, opInt64
	case reflect.Uint:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUint(p, t) }, opUint
	case reflect.Uint8:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUint8(p, t) }, opUint8
	case reflect.Uint16:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUint16(p, t) }, opUint16
	case reflect.Uint32:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUint32(p, t) }, opUint32
	case reflect.Uint64:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUint64(p, t) }, opUint64
	case reflect.Uintptr:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decUintptr(p, t) }, opUintptr
	case reflect.Float32:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decFloat32(p, t) }, opFloat32
	case reflect.Float64:
		return func(d *decodeState, p unsafe.Pointer) error { return d.decFloat64(p, t) }, opFloat64
	case reflect.String:
		if t == numberType {
			return decodeNumber, opNone
		}
		return func(d *decodeState, p unsafe.Pointer) error { return d.decString(p, t) }, opString
	case reflect.Interface:
		if t.NumMethod() == 0 {
			return decodeEface, opNone
		}
		return ifaceDecoder(t), opNone
	case reflect.Struct:
		return bl.structDecoder(t), opNone
	case reflect.Map:
		return bl.mapDecoder(t), opNone
	case reflect.Slice:
		return bl.sliceDecoder(t), opNone
	case reflect.Array:
		return bl.arrayDecoder(t), opNone
	case reflect.Pointer:
		return bl.ptrDecoder(t), opNone
	}
	// chan, func, complex, unsafe.Pointer: only null is accepted.
	return func(d *decodeState, p unsafe.Pointer) error {
		if d.data[d.pos] == 'n' {
			return d.null()
		}
		return d.typeMismatch(t)
	}, opNone
}

// ---------------------------------------------------------------------------
// Primitives

func (d *decodeState) decBool(p unsafe.Pointer, t reflect.Type) (err error) {
	switch d.data[d.pos] {
	case 't':
		if d.pos, err = skipLiteral(d.data, d.pos, "true"); err == nil {
			*(*bool)(p) = true
		}
		return err
	case 'f':
		if d.pos, err = skipLiteral(d.data, d.pos, "false"); err == nil {
			*(*bool)(p) = false
		}
		return err
	case 'n':
		return d.null()
	}
	return d.typeMismatch(t)
}

func isNumStart(c byte) bool { return c == '-' || isDigit(c) }

func (d *decodeState) decInt(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readInt(t, uint(unsafe.Sizeof(int(0))*8))
	if ok {
		*(*int)(p) = int(v)
	}
	return err
}
func (d *decodeState) decInt8(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readInt(t, 8)
	if ok {
		*(*int8)(p) = int8(v)
	}
	return err
}
func (d *decodeState) decInt16(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readInt(t, 16)
	if ok {
		*(*int16)(p) = int16(v)
	}
	return err
}
func (d *decodeState) decInt32(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readInt(t, 32)
	if ok {
		*(*int32)(p) = int32(v)
	}
	return err
}
func (d *decodeState) decInt64(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readInt(t, 64)
	if ok {
		*(*int64)(p) = v
	}
	return err
}
func (d *decodeState) decUint(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, uint(unsafe.Sizeof(uint(0))*8))
	if ok {
		*(*uint)(p) = uint(v)
	}
	return err
}
func (d *decodeState) decUint8(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, 8)
	if ok {
		*(*uint8)(p) = uint8(v)
	}
	return err
}
func (d *decodeState) decUint16(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, 16)
	if ok {
		*(*uint16)(p) = uint16(v)
	}
	return err
}
func (d *decodeState) decUint32(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, 32)
	if ok {
		*(*uint32)(p) = uint32(v)
	}
	return err
}
func (d *decodeState) decUint64(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, 64)
	if ok {
		*(*uint64)(p) = v
	}
	return err
}
func (d *decodeState) decUintptr(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.readUint(t, uint(unsafe.Sizeof(uintptr(0))*8))
	if ok {
		*(*uintptr)(p) = uintptr(v)
	}
	return err
}

func (d *decodeState) floatValue(t reflect.Type, bitSize int) (float64, bool, error) {
	c := d.data[d.pos]
	if isNumStart(c) {
		return d.readFloat(t, bitSize)
	}
	if c == 'n' {
		return 0, false, d.null()
	}
	return 0, false, d.typeMismatch(t)
}

func (d *decodeState) decFloat32(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.floatValue(t, 32)
	if ok {
		*(*float32)(p) = float32(v)
	}
	return err
}
func (d *decodeState) decFloat64(p unsafe.Pointer, t reflect.Type) error {
	v, ok, err := d.floatValue(t, 64)
	if ok {
		*(*float64)(p) = v
	}
	return err
}

func (d *decodeState) decString(p unsafe.Pointer, t reflect.Type) error {
	c := d.data[d.pos]
	if c == '"' {
		s, err := d.readString()
		if err != nil {
			return err
		}
		*(*string)(p) = s
		return nil
	}
	if c == 'n' {
		return d.null()
	}
	return d.typeMismatch(t)
}

func decodeNumber(d *decodeState, p unsafe.Pointer) error {
	c := d.data[d.pos]
	switch {
	case isNumStart(c):
		start := d.pos
		end, err := skipNumber(d.data, start)
		if err != nil {
			return err
		}
		d.pos = end
		*(*string)(p) = string(d.data[start:end])
		return nil
	case c == '"':
		s, err := d.readString()
		if err != nil {
			return err
		}
		if !isValidNumber(s) {
			return fmt.Errorf("json: invalid number literal, trying to unmarshal %q into Number", `"`+s+`"`)
		}
		*(*string)(p) = s
		return nil
	case c == 'n':
		return d.null()
	}
	return d.typeMismatch(numberType)
}

// rawValue returns the raw bytes of the value at d.pos and skips it. With
// string-backed input the bytes are copied, because user code receiving
// them is allowed to scribble on its argument.
func (d *decodeState) rawValue() ([]byte, error) {
	start := d.pos
	end, err := skipValue(d.data, start, d.depth)
	if err != nil {
		return nil, err
	}
	d.pos = end
	raw := d.data[start:end:end]
	if d.readOnly {
		raw = bytes.Clone(raw)
	}
	return raw, nil
}

func decodeTime(d *decodeState, p unsafe.Pointer) error {
	start := d.pos
	end, err := skipValue(d.data, start, d.depth)
	if err != nil {
		return err
	}
	d.pos = end
	// time.Time.UnmarshalJSON neither retains nor modifies its input.
	return (*time.Time)(p).UnmarshalJSON(d.data[start:end])
}

func unmarshalerDecoder(t reflect.Type) decFunc {
	return func(d *decodeState, p unsafe.Pointer) error {
		raw, err := d.rawValue()
		if err != nil {
			return err
		}
		return ptrIface(t, p).(Unmarshaler).UnmarshalJSON(raw)
	}
}

func textUnmarshalerDecoder(t reflect.Type) decFunc {
	return func(d *decodeState, p unsafe.Pointer) error {
		c := d.data[d.pos]
		if c == '"' {
			s, err := d.readStringBytes()
			if err != nil {
				return err
			}
			if d.readOnly {
				s = bytes.Clone(s)
			}
			return ptrIface(t, p).(encoding.TextUnmarshaler).UnmarshalText(s)
		}
		if c == 'n' {
			return d.null()
		}
		return d.typeMismatch(t)
	}
}

// ---------------------------------------------------------------------------
// Pointers and interfaces

func (bl *decBuilder) ptrDecoder(t reflect.Type) decFunc {
	et := t.Elem()
	elem, _ := bl.build(et)
	if et.Kind() != reflect.Pointer && et.Name() == "" {
		// Unnamed element types (e.g. struct{ time.Time }) can still gain
		// methods through embedding; encoding/json honours them when the
		// value is reached through a pointer.
		if t.Implements(unmarshalerType) {
			elem = unmarshalerDecoder(et)
		} else if t.Implements(textUnmarshalerType) {
			elem = textUnmarshalerDecoder(et)
		}
	}
	return func(d *decodeState, p unsafe.Pointer) error {
		if d.data[d.pos] == 'n' {
			if err := d.null(); err != nil {
				return err
			}
			*(*unsafe.Pointer)(p) = nil
			return nil
		}
		ptr := *(*unsafe.Pointer)(p)
		if ptr == nil {
			ptr = unsafeNew(et)
			*(*unsafe.Pointer)(p) = ptr
		}
		return elem(d, ptr)
	}
}

// decodeEface decodes into an empty interface.
func decodeEface(d *decodeState, p unsafe.Pointer) error {
	ip := (*any)(p)
	if *ip != nil && d.data[d.pos] != 'n' {
		// Like encoding/json: if the interface holds a non-nil pointer,
		// decode into the pointed-to value.
		if rv := reflect.ValueOf(*ip); rv.Kind() == reflect.Pointer && !rv.IsNil() {
			return decoderForPtr(*ip)(d, rv.UnsafePointer())
		}
	}
	v, err := d.readAny()
	if err != nil {
		return err
	}
	*ip = v
	return nil
}

func ifaceDecoder(t reflect.Type) decFunc {
	return func(d *decodeState, p unsafe.Pointer) error {
		v := reflect.NewAt(t, p).Elem()
		if d.data[d.pos] == 'n' {
			if err := d.null(); err != nil {
				return err
			}
			v.SetZero()
			return nil
		}
		if !v.IsNil() {
			if e := v.Elem(); e.Kind() == reflect.Pointer && !e.IsNil() {
				return decoderForPtr(e.Interface())(d, e.UnsafePointer())
			}
		}
		return d.typeMismatch(t)
	}
}

// readAny decodes the value at d.pos into the default dynamic
// representation (map[string]any, []any, string, float64, bool, nil).
func (d *decodeState) readAny() (any, error) {
	switch c := d.data[d.pos]; c {
	case '"':
		s, err := d.readString()
		if err != nil {
			return nil, err
		}
		return s, nil
	case '{':
		m, err := d.readObject(nil)
		if err != nil {
			return nil, err
		}
		return m, nil
	case '[':
		s, err := d.readArray()
		if err != nil {
			return nil, err
		}
		return s, nil
	case 't':
		var err error
		d.pos, err = skipLiteral(d.data, d.pos, "true")
		return err == nil, err
	case 'f':
		var err error
		if d.pos, err = skipLiteral(d.data, d.pos, "false"); err != nil {
			return nil, err
		}
		return false, nil
	case 'n':
		return nil, d.null()
	default:
		if !isNumStart(c) {
			return nil, errInvalidChar(c, d.pos, "looking for beginning of value")
		}
		if d.useNumber {
			start := d.pos
			end, err := skipNumber(d.data, start)
			if err != nil {
				return nil, err
			}
			d.pos = end
			return Number(d.data[start:end]), nil
		}
		f, ok, err := d.readFloat(float64Type, 64)
		if !ok {
			return nil, err
		}
		return f, nil
	}
}

// readObject decodes the object at d.pos into m (allocating it when nil).
// Members are first collected on a scratch stack so the map can be created
// with its final size, avoiding incremental growth and rehashing.
func (d *decodeState) readObject(m map[string]any) (map[string]any, error) {
	data := d.data
	d.depth++
	if d.depth > maxDepth {
		return nil, errDepth(d.pos)
	}
	i := skipWS(data, d.pos+1)
	if i >= len(data) {
		return nil, errUnexpectedEOF(i)
	}
	if data[i] == '}' {
		d.pos = i + 1
		d.depth--
		if m == nil {
			m = map[string]any{}
		}
		return m, nil
	}
	base := len(d.kvs)
	for {
		if data[i] != '"' {
			return nil, errInvalidChar(data[i], i, "looking for beginning of object key string")
		}
		d.pos = i
		key, err := d.readKey()
		if err != nil {
			return nil, err
		}
		i = skipWS(data, d.pos)
		if i >= len(data) {
			return nil, errUnexpectedEOF(i)
		}
		if data[i] != ':' {
			return nil, errInvalidChar(data[i], i, "after object key")
		}
		i = skipWS(data, i+1)
		if i >= len(data) {
			return nil, errUnexpectedEOF(i)
		}
		d.pos = i
		v, err := d.readAny()
		if err != nil {
			return nil, err
		}
		d.kvs = append(d.kvs, strAny{key, v})
		i = skipWS(data, d.pos)
		if i >= len(data) {
			return nil, errUnexpectedEOF(i)
		}
		if data[i] == ',' {
			i = skipWS(data, i+1)
			if i >= len(data) {
				return nil, errUnexpectedEOF(i)
			}
			continue
		}
		if data[i] == '}' {
			break
		}
		return nil, errInvalidChar(data[i], i, "after object key:value pair")
	}
	d.pos = i + 1
	d.depth--
	kvs := d.kvs[base:]
	if m == nil {
		m = make(map[string]any, len(kvs))
	}
	for j := range kvs {
		m[kvs[j].k] = kvs[j].v
	}
	clear(kvs)
	d.kvs = d.kvs[:base]
	return m, nil
}

// readArray decodes the array at d.pos into an exactly sized []any.
func (d *decodeState) readArray() ([]any, error) {
	data := d.data
	d.depth++
	if d.depth > maxDepth {
		return nil, errDepth(d.pos)
	}
	i := skipWS(data, d.pos+1)
	if i >= len(data) {
		return nil, errUnexpectedEOF(i)
	}
	if data[i] == ']' {
		d.pos = i + 1
		d.depth--
		return []any{}, nil
	}
	base := len(d.anys)
	for {
		d.pos = i
		v, err := d.readAny()
		if err != nil {
			return nil, err
		}
		d.anys = append(d.anys, v)
		i = skipWS(data, d.pos)
		if i >= len(data) {
			return nil, errUnexpectedEOF(i)
		}
		if data[i] == ',' {
			i = skipWS(data, i+1)
			if i >= len(data) {
				return nil, errUnexpectedEOF(i)
			}
			continue
		}
		if data[i] == ']' {
			break
		}
		return nil, errInvalidChar(data[i], i, "after array element")
	}
	d.pos = i + 1
	d.depth--
	vals := d.anys[base:]
	out := make([]any, len(vals))
	copy(out, vals)
	clear(vals)
	d.anys = d.anys[:base]
	return out, nil
}

// ---------------------------------------------------------------------------
// Slices and arrays

func decodeByteSliceString(d *decodeState, p unsafe.Pointer) error {
	s, err := d.readStringBytes()
	if err != nil {
		return err
	}
	b := make([]byte, base64.StdEncoding.DecodedLen(len(s)))
	n, err := base64.StdEncoding.Decode(b, s)
	if err != nil {
		d.saveError(err)
		return nil
	}
	*(*[]byte)(p) = b[:n]
	return nil
}

func (bl *decBuilder) sliceDecoder(t reflect.Type) decFunc {
	et := t.Elem()
	if et == anyType {
		return func(d *decodeState, p unsafe.Pointer) error {
			switch d.data[d.pos] {
			case '[':
				s, err := d.readArray()
				if err != nil {
					return err
				}
				*(*[]any)(p) = s
				return nil
			case 'n':
				*(*[]any)(p) = nil
				return d.null()
			}
			return d.typeMismatch(t)
		}
	}
	elem, op := bl.build(et)
	size := et.Size()
	isBytes := et.Kind() == reflect.Uint8
	initCap := 4
	if size > 128 {
		initCap = 1
	}
	return func(d *decodeState, p unsafe.Pointer) error {
		data := d.data
		h := (*sliceHeader)(p)
		switch data[d.pos] {
		case '[':
		case 'n':
			if err := d.null(); err != nil {
				return err
			}
			*h = sliceHeader{}
			return nil
		case '"':
			if isBytes {
				return decodeByteSliceString(d, p)
			}
			fallthrough
		default:
			return d.typeMismatch(t)
		}
		d.depth++
		if d.depth > maxDepth {
			return errDepth(d.pos)
		}
		i := skipWS(data, d.pos+1)
		if i >= len(data) {
			return errUnexpectedEOF(i)
		}
		if data[i] == ']' {
			d.pos = i + 1
			d.depth--
			*h = sliceHeader{data: unsafe.Pointer(&zeroBase)}
			return nil
		}
		h.len = 0
		n := 0
		for {
			if n >= h.cap {
				// Typed growth (copies existing elements with write
				// barriers and returns zeroed spare capacity).
				grow := 1
				if h.cap == 0 {
					grow = initCap
				}
				h.len = n
				reflect.NewAt(t, p).Elem().Grow(grow)
			}
			d.pos = i
			ptr := unsafe.Add(h.data, uintptr(n)*size)
			n++
			var err error
			switch op {
			case opString:
				err = d.decString(ptr, et)
			case opInt:
				err = d.decInt(ptr, et)
			case opInt64:
				err = d.decInt64(ptr, et)
			case opFloat64:
				err = d.decFloat64(ptr, et)
			case opFloat32:
				err = d.decFloat32(ptr, et)
			case opUint32:
				err = d.decUint32(ptr, et)
			default:
				err = elem(d, ptr)
			}
			if err != nil {
				h.len = n
				return err
			}
			i = d.pos
			if i < len(data) && data[i] == ',' {
				// Compact input: no whitespace around the separator.
				i++
				if i < len(data) && data[i] > ' ' {
					continue
				}
				i--
			}
			i = skipWS(data, i)
			if i >= len(data) {
				h.len = n
				return errUnexpectedEOF(i)
			}
			if data[i] == ',' {
				i = skipWS(data, i+1)
				if i >= len(data) {
					h.len = n
					return errUnexpectedEOF(i)
				}
				continue
			}
			h.len = n
			if data[i] == ']' {
				d.pos = i + 1
				d.depth--
				return nil
			}
			return errInvalidChar(data[i], i, "after array element")
		}
	}
}

func (bl *decBuilder) arrayDecoder(t reflect.Type) decFunc {
	et := t.Elem()
	elem, _ := bl.build(et)
	size := et.Size()
	length := t.Len()
	return func(d *decodeState, p unsafe.Pointer) error {
		data := d.data
		switch data[d.pos] {
		case '[':
		case 'n':
			return d.null()
		default:
			return d.typeMismatch(t)
		}
		d.depth++
		if d.depth > maxDepth {
			return errDepth(d.pos)
		}
		i := skipWS(data, d.pos+1)
		if i >= len(data) {
			return errUnexpectedEOF(i)
		}
		n := 0
		if data[i] == ']' {
			i++
		} else {
			for {
				d.pos = i
				var err error
				if n < length {
					err = elem(d, unsafe.Add(p, uintptr(n)*size))
				} else {
					err = d.skip() // ran out of fixed array
				}
				if err != nil {
					return err
				}
				n++
				i = skipWS(data, d.pos)
				if i >= len(data) {
					return errUnexpectedEOF(i)
				}
				if data[i] == ',' {
					i = skipWS(data, i+1)
					if i >= len(data) {
						return errUnexpectedEOF(i)
					}
					continue
				}
				if data[i] == ']' {
					i++
					break
				}
				return errInvalidChar(data[i], i, "after array element")
			}
		}
		d.pos = i
		d.depth--
		if n < length {
			// zero remainder of array
			rest := reflect.NewAt(t, p).Elem()
			for ; n < length; n++ {
				rest.Index(n).SetZero()
			}
		}
		return nil
	}
}

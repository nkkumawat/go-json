package fastjson

import (
	"fmt"
	"reflect"
	"strconv"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

type decField struct {
	name   string
	offset uintptr
	steps  []ptrStep
	op     uint8
	typ    reflect.Type
	fn     decFunc
}

type structDecoder struct {
	t      reflect.Type
	fields []decField
	// table is an open-addressing hash table of field index+1 keyed by
	// hashKey(name); zero marks an empty slot.
	table  []uint16
	shift  uint
	folded map[string]int // case-folded name -> first matching field
}

func (bl *decBuilder) structDecoder(t reflect.Type) decFunc {
	fields := typeFields(t)
	sd := &structDecoder{t: t, fields: make([]decField, len(fields))}
	for i := range fields {
		f := &fields[i]
		df := &sd.fields[i]
		df.name = f.name
		df.offset = f.offset
		df.steps = f.steps
		df.typ = f.typ
		if f.quoted {
			inner, _ := bl.build(f.typ)
			df.fn = quotedDecoder(f.typ, inner)
		} else {
			df.fn, df.op = bl.build(f.typ)
		}
	}
	if len(fields) >= 1<<15 {
		panic("fastjson: struct has too many fields: " + t.String())
	}
	size := 4
	bitsN := uint(2)
	for size < len(fields)*2 {
		size <<= 1
		bitsN++
	}
	sd.table = make([]uint16, size)
	sd.shift = 64 - bitsN
	sd.folded = make(map[string]int, len(fields))
	for i := range sd.fields {
		name := sd.fields[i].name
		idx := hashKey(s2b(name)) >> sd.shift
		for sd.table[idx] != 0 {
			idx = (idx + 1) & uint64(size-1)
		}
		sd.table[idx] = uint16(i + 1)
		fold := string(appendFoldedName(nil, s2b(name)))
		if _, ok := sd.folded[fold]; !ok {
			sd.folded[fold] = i // first folded match takes precedence
		}
	}
	return sd.decode
}

// foldRune returns the smallest rune for all runes in the same fold set.
func foldRune(r rune) rune {
	for {
		r2 := unicode.SimpleFold(r)
		if r2 <= r {
			return r2
		}
		r = r2
	}
}

// appendFoldedName mirrors encoding/json's case folding for field names.
func appendFoldedName(out, in []byte) []byte {
	for i := 0; i < len(in); {
		if c := in[i]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			out = append(out, c)
			i++
			continue
		}
		r, n := utf8.DecodeRune(in[i:])
		out = utf8.AppendRune(out, foldRune(r))
		i += n
	}
	return out
}

// lookup finds the field for key: exact match first, then case-insensitive.
func (sd *structDecoder) lookup(key []byte) int {
	mask := uint64(len(sd.table) - 1)
	for idx := hashKey(key) >> sd.shift; ; idx = (idx + 1) & mask {
		e := sd.table[idx]
		if e == 0 {
			break
		}
		if sd.fields[e-1].name == string(key) {
			return int(e - 1)
		}
	}
	var buf [64]byte
	if i, ok := sd.folded[string(appendFoldedName(buf[:0], key))]; ok {
		return i
	}
	return -1
}

func (sd *structDecoder) decode(d *decodeState, p unsafe.Pointer) error {
	data := d.data
	i := d.pos
	if data[i] != '{' {
		if data[i] == 'n' {
			return d.null()
		}
		return d.typeMismatch(sd.t)
	}
	d.depth++
	depth := d.depth
	if depth > maxDepth {
		return errDepth(i)
	}
	i = skipWS(data, i+1)
	if i >= len(data) {
		return errUnexpectedEOF(i)
	}
	if data[i] == '}' {
		d.pos = i + 1
		d.depth--
		return nil
	}
	next := 0 // index of the field expected next (documents usually follow declaration order)
	for {
		if data[i] != '"' {
			return errInvalidChar(data[i], i, "looking for beginning of object key string")
		}
		d.pos = i
		key, err := d.readStringBytes()
		if err != nil {
			return err
		}
		var f *decField
		if next < len(sd.fields) && sd.fields[next].name == string(key) {
			f = &sd.fields[next]
			next++
		} else if idx := sd.lookup(key); idx >= 0 {
			f = &sd.fields[idx]
			next = idx + 1
		}
		i = d.pos
		if i+1 < len(data) && data[i] == ':' && data[i+1] > ' ' {
			i++ // compact input: `"key":value`
		} else {
			i = skipWS(data, i)
			if i >= len(data) {
				return errUnexpectedEOF(i)
			}
			if data[i] != ':' {
				return errInvalidChar(data[i], i, "after object key")
			}
			i = skipWS(data, i+1)
			if i >= len(data) {
				return errUnexpectedEOF(i)
			}
		}
		d.pos = i

		if f == nil {
			if d.disallowUnknown {
				d.saveError(fmt.Errorf("json: unknown field %q", key))
			}
			if err = d.skip(); err != nil {
				return err
			}
		} else {
			fp := p
			if f.steps != nil {
				if fp = d.followSteps(fp, f.steps); fp == nil {
					if err = d.skip(); err != nil {
						return err
					}
					goto next
				}
			}
			fp = unsafe.Add(fp, f.offset)
			switch f.op {
			case opString:
				err = d.decString(fp, f.typ)
			case opInt:
				err = d.decInt(fp, f.typ)
			case opInt64:
				err = d.decInt64(fp, f.typ)
			case opFloat64:
				err = d.decFloat64(fp, f.typ)
			case opBool:
				err = d.decBool(fp, f.typ)
			default:
				err = f.fn(d, fp)
			}
			if err != nil {
				return err
			}
			if d.errDepth > depth {
				d.attributeError(sd.t, f.name, depth)
			}
		}
	next:
		i = d.pos
		if i+1 < len(data) && data[i] == ',' && data[i+1] == '"' {
			i++ // compact input: `,"key"`
			continue
		}
		i = skipWS(data, i)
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
		if data[i] == '}' {
			d.pos = i + 1
			d.depth--
			return nil
		}
		return errInvalidChar(data[i], i, "after object key:value pair")
	}
}

// followSteps walks (allocating as needed) the embedded pointers leading to
// a promoted field. It returns nil when the field cannot be set.
func (d *decodeState) followSteps(p unsafe.Pointer, steps []ptrStep) unsafe.Pointer {
	for i := range steps {
		st := &steps[i]
		slot := (*unsafe.Pointer)(unsafe.Add(p, st.offset))
		if *slot == nil {
			if st.unexported {
				d.saveError(fmt.Errorf("json: cannot set embedded pointer to unexported struct: %v", st.elem))
				return nil
			}
			*slot = unsafeNew(st.elem)
		}
		p = *slot
	}
	return p
}

// attributeError adds struct/field context to a freshly recorded type error
// while the decoder unwinds through the enclosing structs.
func (d *decodeState) attributeError(t reflect.Type, field string, depth int) {
	d.errDepth = depth
	te := d.typeErr
	if te == nil {
		return
	}
	if te.Struct == "" {
		te.Struct = t.Name()
	}
	if te.Field == "" {
		te.Field = field
	} else {
		te.Field = field + "." + te.Field
	}
}

// quotedDecoder implements the `,string` tag option, following the rules of
// encoding/json's literalStore(fromQuoted=true) case by case.
func quotedDecoder(t reflect.Type, inner decFunc) decFunc {
	bt := t // type of the stored value
	isPtr := t.Kind() == reflect.Pointer && t.Name() == ""
	if isPtr {
		bt = t.Elem()
	}
	var isUnmarshaler, isTextUnmarshaler bool
	if bt.Kind() != reflect.Pointer && bt.Name() != "" {
		pt := reflect.PointerTo(bt)
		isUnmarshaler = pt.Implements(unmarshalerType)
		isTextUnmarshaler = !isUnmarshaler && pt.Implements(textUnmarshalerType)
	}
	return func(d *decodeState, p unsafe.Pointer) error {
		switch d.data[d.pos] {
		case 'n':
			return inner(d, p)
		case '"':
		default:
			if err := d.skip(); err != nil {
				return err
			}
			d.saveError(fmt.Errorf("json: invalid use of ,string struct tag, trying to unmarshal unquoted value into %v", t))
			return nil
		}
		start := d.pos
		s, err := d.readStringBytes()
		if err != nil {
			return err
		}
		item := append([]byte(nil), s...)
		invalid := func(typ reflect.Type) error {
			return fmt.Errorf("json: invalid use of ,string struct tag, trying to unmarshal %q into %v", item, typ)
		}
		if len(item) == 0 {
			d.saveError(invalid(t))
			return nil
		}
		c := item[0]
		if isPtr {
			if c == 'n' {
				if string(item) != "null" {
					d.saveError(invalid(t))
				} else {
					*(*unsafe.Pointer)(p) = nil
				}
				return nil
			}
			slot := (*unsafe.Pointer)(p)
			if *slot == nil {
				*slot = unsafeNew(bt)
			}
			p = *slot
		}
		// unquote decodes item as a JSON string literal.
		unquote := func() ([]byte, bool) {
			if end, err := skipString(item, 1); len(item) < 2 || err != nil || end != len(item) {
				return nil, false
			}
			return unescape(nil, item[1:len(item)-1])
		}
		if isUnmarshaler {
			return ptrIface(bt, p).(Unmarshaler).UnmarshalJSON(item)
		}
		if isTextUnmarshaler {
			if c != '"' {
				d.saveError(invalid(bt))
				return nil
			}
			us, ok := unquote()
			if !ok {
				return invalid(bt)
			}
			return ptrIface(bt, p).(interface{ UnmarshalText([]byte) error }).UnmarshalText(us)
		}
		kind := bt.Kind()
		switch {
		case c == 'n':
			if string(item) != "null" {
				d.saveError(invalid(bt))
			}
		case c == 't' || c == 'f':
			if str := string(item); str != "true" && str != "false" || kind != reflect.Bool {
				d.saveError(invalid(bt))
			} else {
				*(*bool)(p) = c == 't'
			}
		case c == '"':
			us, ok := unquote()
			if !ok {
				return invalid(bt)
			}
			if kind != reflect.String {
				d.saveTypeError("string", bt, start)
				return nil
			}
			if bt == numberType && !isValidNumber(string(us)) {
				return fmt.Errorf("json: invalid number literal, trying to unmarshal %q into Number", item)
			}
			*(*string)(p) = string(us)
		default:
			if c != '-' && !isDigit(c) {
				return invalid(bt)
			}
			str := string(item)
			v := reflect.NewAt(bt, p).Elem()
			switch kind {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				n, err := strconv.ParseInt(str, 10, 64)
				if err != nil || v.OverflowInt(n) {
					d.saveTypeError("number "+str, bt, start)
					return nil
				}
				v.SetInt(n)
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
				n, err := strconv.ParseUint(str, 10, 64)
				if err != nil || v.OverflowUint(n) {
					d.saveTypeError("number "+str, bt, start)
					return nil
				}
				v.SetUint(n)
			case reflect.Float32, reflect.Float64:
				n, err := strconv.ParseFloat(str, bt.Bits())
				if err != nil || v.OverflowFloat(n) {
					d.saveTypeError("number "+str, bt, start)
					return nil
				}
				v.SetFloat(n)
			default:
				if bt == numberType {
					*(*string)(p) = str
					return nil
				}
				return invalid(bt)
			}
		}
		return nil
	}
}

// ---------------------------------------------------------------------------
// Maps

func (bl *decBuilder) mapDecoder(t reflect.Type) decFunc {
	kt, et := t.Key(), t.Elem()
	keyText := reflect.PointerTo(kt).Implements(textUnmarshalerType)
	if !keyText {
		switch kt.Kind() {
		case reflect.String,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		default:
			return func(d *decodeState, p unsafe.Pointer) error {
				if d.data[d.pos] == 'n' {
					if err := d.null(); err != nil {
						return err
					}
					reflect.NewAt(t, p).Elem().SetZero()
					return nil
				}
				return d.typeMismatch(t)
			}
		}
	}
	if kt.Kind() == reflect.String && !keyText {
		switch et {
		case anyType:
			return func(d *decodeState, p unsafe.Pointer) error {
				switch d.data[d.pos] {
				case '{':
					mp := (*map[string]any)(p)
					m, err := d.readObject(*mp)
					if err != nil {
						return err
					}
					*mp = m
					return nil
				case 'n':
					*(*map[string]any)(p) = nil
					return d.null()
				}
				return d.typeMismatch(t)
			}
		case stringType:
			return mapStrDecoder[string](t, bl)
		case reflect.TypeFor[int]():
			return mapStrDecoder[int](t, bl)
		case reflect.TypeFor[int64]():
			return mapStrDecoder[int64](t, bl)
		case float64Type:
			return mapStrDecoder[float64](t, bl)
		case reflect.TypeFor[bool]():
			return mapStrDecoder[bool](t, bl)
		}
	}
	elem, _ := bl.build(et)
	md := &reflectMapDecoder{t: t, kt: kt, et: et, elem: elem, keyText: keyText}
	return md.decode
}

// mapStrDecoder builds a reflection-free decoder for string-keyed maps whose
// element type is exactly V.
func mapStrDecoder[V any](t reflect.Type, bl *decBuilder) decFunc {
	elem, _ := bl.build(t.Elem())
	return func(d *decodeState, p unsafe.Pointer) error {
		data := d.data
		mp := (*map[string]V)(p)
		switch data[d.pos] {
		case '{':
		case 'n':
			*mp = nil
			return d.null()
		default:
			return d.typeMismatch(t)
		}
		d.depth++
		if d.depth > maxDepth {
			return errDepth(d.pos)
		}
		m := *mp
		if m == nil {
			m = make(map[string]V)
			*mp = m
		}
		i := skipWS(data, d.pos+1)
		if i >= len(data) {
			return errUnexpectedEOF(i)
		}
		if data[i] == '}' {
			d.pos = i + 1
			d.depth--
			return nil
		}
		v := new(V) // one scratch element per map, reset for every member
		for {
			if data[i] != '"' {
				return errInvalidChar(data[i], i, "looking for beginning of object key string")
			}
			d.pos = i
			key, err := d.readString()
			if err != nil {
				return err
			}
			i = skipWS(data, d.pos)
			if i >= len(data) {
				return errUnexpectedEOF(i)
			}
			if data[i] != ':' {
				return errInvalidChar(data[i], i, "after object key")
			}
			i = skipWS(data, i+1)
			if i >= len(data) {
				return errUnexpectedEOF(i)
			}
			d.pos = i
			var zero V
			*v = zero
			if err = elem(d, unsafe.Pointer(v)); err != nil {
				return err
			}
			m[key] = *v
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
			if data[i] == '}' {
				d.pos = i + 1
				d.depth--
				return nil
			}
			return errInvalidChar(data[i], i, "after object key:value pair")
		}
	}
}

type reflectMapDecoder struct {
	t, kt, et reflect.Type
	elem      decFunc
	keyText   bool
}

func (md *reflectMapDecoder) decode(d *decodeState, p unsafe.Pointer) error {
	data := d.data
	mv := reflect.NewAt(md.t, p).Elem()
	switch data[d.pos] {
	case '{':
	case 'n':
		if err := d.null(); err != nil {
			return err
		}
		mv.SetZero()
		return nil
	default:
		return d.typeMismatch(md.t)
	}
	d.depth++
	if d.depth > maxDepth {
		return errDepth(d.pos)
	}
	if mv.IsNil() {
		mv.Set(reflect.MakeMap(md.t))
	}
	i := skipWS(data, d.pos+1)
	if i >= len(data) {
		return errUnexpectedEOF(i)
	}
	if data[i] == '}' {
		d.pos = i + 1
		d.depth--
		return nil
	}
	// Reusable, addressable scratch key and element.
	kv := reflect.New(md.kt).Elem()
	ev := reflect.New(md.et).Elem()
	kp, ep := kv.Addr().UnsafePointer(), ev.Addr().UnsafePointer()
	for {
		if data[i] != '"' {
			return errInvalidChar(data[i], i, "looking for beginning of object key string")
		}
		d.pos = i
		keyStart := i
		key, err := d.readStringBytes()
		if err != nil {
			return err
		}
		ks := string(key) // the value decoder may reuse the scratch buffer
		i = skipWS(data, d.pos)
		if i >= len(data) {
			return errUnexpectedEOF(i)
		}
		if data[i] != ':' {
			return errInvalidChar(data[i], i, "after object key")
		}
		i = skipWS(data, i+1)
		if i >= len(data) {
			return errUnexpectedEOF(i)
		}
		d.pos = i
		ev.SetZero()
		if err = md.elem(d, ep); err != nil {
			return err
		}
		// Like encoding/json, the key is converted after the value has
		// been decoded, so a value error is reported first.
		keyOK := true
		switch {
		case md.keyText:
			kv.SetZero()
			if err := ptrIface(md.kt, kp).(interface{ UnmarshalText([]byte) error }).UnmarshalText([]byte(ks)); err != nil {
				return err
			}
		case md.kt.Kind() == reflect.String:
			*(*string)(kp) = ks
		default:
			switch md.kt.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				n, err := strconv.ParseInt(ks, 10, 64)
				if err != nil || md.kt.OverflowInt(n) {
					d.saveTypeError("number "+ks, md.kt, keyStart)
					keyOK = false
				} else {
					kv.SetInt(n)
				}
			default:
				n, err := strconv.ParseUint(ks, 10, 64)
				if err != nil || md.kt.OverflowUint(n) {
					d.saveTypeError("number "+ks, md.kt, keyStart)
					keyOK = false
				} else {
					kv.SetUint(n)
				}
			}
		}
		if keyOK {
			mv.SetMapIndex(kv, ev)
		}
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
		if data[i] == '}' {
			d.pos = i + 1
			d.depth--
			return nil
		}
		return errInvalidChar(data[i], i, "after object key:value pair")
	}
}

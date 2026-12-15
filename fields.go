package fastjson

import (
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// ptrStep describes one pointer hop through an embedded *struct on the way
// to a promoted field.
type ptrStep struct {
	offset     uintptr      // offset of the pointer within the current struct
	elem       reflect.Type // struct type pointed to
	unexported bool         // the embedded pointer field is unexported (cannot be set)
}

// structField is the resolved description of one JSON-visible struct field,
// following the same visibility and dominance rules as encoding/json.
type structField struct {
	name      string
	tagged    bool
	index     []int
	typ       reflect.Type // actual field type
	omitEmpty bool
	omitZero  bool
	quoted    bool

	steps  []ptrStep // pointer hops through embedded *structs (usually nil)
	offset uintptr   // offset from the last hop (or the struct start)
}

func parseTag(tag string) (name string, opts string) {
	name, opts, _ = strings.Cut(tag, ",")
	return name, opts
}

func tagContains(opts, opt string) bool {
	for opts != "" {
		var name string
		name, opts, _ = strings.Cut(opts, ",")
		if name == opt {
			return true
		}
	}
	return false
}

func isValidTag(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c):
			// Backslash and quote chars are reserved, but
			// otherwise any punctuation chars are allowed
			// in a tag name.
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			return false
		}
	}
	return true
}

// typeFields returns the list of fields that JSON should recognize for the
// struct type t. The algorithm is a breadth-first search over the set of
// structs to include - the top struct and then any reachable anonymous
// structs - and mirrors encoding/json exactly.
func typeFields(t reflect.Type) []structField {
	current := []structField{}
	next := []structField{{typ: t}}
	var count, nextCount map[reflect.Type]int
	visited := map[reflect.Type]bool{}
	var fields []structField

	for len(next) > 0 {
		current, next = next, current[:0]
		count, nextCount = nextCount, map[reflect.Type]int{}

		for _, f := range current {
			if visited[f.typ] {
				continue
			}
			visited[f.typ] = true

			for i := 0; i < f.typ.NumField(); i++ {
				sf := f.typ.Field(i)
				if sf.Anonymous {
					t := sf.Type
					if t.Kind() == reflect.Pointer {
						t = t.Elem()
					}
					if !sf.IsExported() && t.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, opts := parseTag(tag)
				if !isValidTag(name) {
					name = ""
				}
				index := make([]int, len(f.index)+1)
				copy(index, f.index)
				index[len(f.index)] = i

				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}

				quoted := false
				if tagContains(opts, "string") {
					switch ft.Kind() {
					case reflect.Bool,
						reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
						reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
						reflect.Float32, reflect.Float64,
						reflect.String:
						quoted = true
					}
				}

				if name != "" || !sf.Anonymous || ft.Kind() != reflect.Struct {
					tagged := name != ""
					if name == "" {
						name = sf.Name
					}
					fields = append(fields, structField{
						name:      name,
						tagged:    tagged,
						index:     index,
						typ:       sf.Type,
						omitEmpty: tagContains(opts, "omitempty"),
						omitZero:  tagContains(opts, "omitzero"),
						quoted:    quoted,
					})
					if count[f.typ] > 1 {
						// Multiple copies of the embedding type at this level:
						// record a duplicate so the name is annihilated.
						fields = append(fields, fields[len(fields)-1])
					}
					continue
				}

				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, structField{name: ft.Name(), index: index, typ: ft})
				}
			}
		}
	}

	slices.SortFunc(fields, func(a, b structField) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		if len(a.index) != len(b.index) {
			return len(a.index) - len(b.index)
		}
		if a.tagged != b.tagged {
			if a.tagged {
				return -1
			}
			return 1
		}
		return slices.Compare(a.index, b.index)
	})

	out := fields[:0]
	for advance, i := 0, 0; i < len(fields); i += advance {
		fi := fields[i]
		for advance = 1; i+advance < len(fields); advance++ {
			if fields[i+advance].name != fi.name {
				break
			}
		}
		if advance == 1 {
			out = append(out, fi)
			continue
		}
		group := fields[i : i+advance]
		if len(group[0].index) == len(group[1].index) && group[0].tagged == group[1].tagged {
			continue // ambiguous: Go's embedding rules hide all of them
		}
		out = append(out, group[0])
	}
	fields = out
	slices.SortFunc(fields, func(a, b structField) int { return slices.Compare(a.index, b.index) })

	for i := range fields {
		resolvePath(t, &fields[i])
	}
	return fields
}

// resolvePath converts a reflect index path into raw offsets and pointer hops.
func resolvePath(t reflect.Type, f *structField) {
	cur := t
	var off uintptr
	for i, idx := range f.index {
		sf := cur.Field(idx)
		off += sf.Offset
		if i == len(f.index)-1 {
			break
		}
		if sf.Type.Kind() == reflect.Pointer {
			f.steps = append(f.steps, ptrStep{offset: off, elem: sf.Type.Elem(), unexported: !sf.IsExported()})
			off = 0
			cur = sf.Type.Elem()
		} else {
			cur = sf.Type
		}
	}
	f.offset = off
}

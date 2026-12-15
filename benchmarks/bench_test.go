package benchmarks

import (
	"bytes"
	stdjson "encoding/json"
	"testing"

	fastjson "github.com/nkkumawat/go-json"
	"github.com/bytedance/sonic"
	gojson "github.com/goccy/go-json"
	jsoniter "github.com/json-iterator/go"
	segjson "github.com/segmentio/encoding/json"
)

type lib struct {
	name      string
	marshal   func(any) ([]byte, error)
	unmarshal func([]byte, any) error
	valid     func([]byte) bool
}

var jsoniterStd = jsoniter.ConfigCompatibleWithStandardLibrary

// libs lists every implementation under test. Each third-party library is
// benchmarked in the configuration that matches encoding/json semantics
// (sorted map keys, HTML escaping) so the comparison is like for like;
// "fastjson-fast" and "sonic-default" show the relaxed configurations.
var libs = []lib{
	{"std", stdjson.Marshal, stdjson.Unmarshal, stdjson.Valid},
	{"fastjson", fastjson.Marshal, fastjson.Unmarshal, fastjson.Valid},
	{"fastjson-fast", fastjson.Fast.Marshal, fastjson.Options{ZeroCopy: true}.Unmarshal, nil},
	{"sonic-std", sonic.ConfigStd.Marshal, sonic.ConfigStd.Unmarshal, sonic.ConfigStd.Valid},
	{"sonic-default", sonic.Marshal, sonic.Unmarshal, nil},
	{"goccy", gojson.Marshal, gojson.Unmarshal, gojson.Valid},
	{"jsoniter", jsoniterStd.Marshal, jsoniterStd.Unmarshal, jsoniterStd.Valid},
	{"segmentio", segjson.Marshal, segjson.Unmarshal, segjson.Valid},
}

type scenario struct {
	name  string
	value any        // value to marshal
	fresh func() any // new zero destination for unmarshal
}

func toAny(b []byte) any {
	var v any
	if err := stdjson.Unmarshal(b, &v); err != nil {
		panic(err)
	}
	return v
}

func mustJSON(v any) []byte {
	b, err := stdjson.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

var scenarios = func() []scenario {
	small := NewSmallUser(42)
	medium := NewOrder(7, 14)
	large := NewOrderPage(150)
	deep := NewDeepTree(64)
	users := make([]SmallUser, 3000)
	for i := range users {
		users[i] = NewSmallUser(i)
	}
	wide := NewWide()
	articles := NewArticles(40)
	metrics := NewMetrics(2000)
	dynMedium := toAny(mustJSON(medium)).(map[string]any)
	dynLarge := toAny(mustJSON(large))
	strMap := map[string]string{}
	for i := 0; i < 200; i++ {
		u := NewSmallUser(i)
		strMap[u.Username] = u.Email
	}
	return []scenario{
		{"Small_300B", &small, func() any { return new(SmallUser) }},
		{"Medium_5KB", &medium, func() any { return new(Order) }},
		{"Large_700KB", &large, func() any { return new(OrderPage) }},
		{"DeepNested", deep, func() any { return new(Tree) }},
		{"LargeArray", &users, func() any { return new([]SmallUser) }},
		{"WideStruct", &wide, func() any { return new(Wide) }},
		{"DynamicMap_5KB", dynMedium, func() any { return new(map[string]any) }},
		{"DynamicAny_700KB", dynLarge, func() any { return new(any) }},
		{"StringMap", strMap, func() any { return new(map[string]string) }},
		{"StringHeavy", &articles, func() any { return new(Articles) }},
		{"NumericHeavy", &metrics, func() any { return new(Metrics) }},
	}
}()

func BenchmarkMarshal(b *testing.B) {
	for _, sc := range scenarios {
		size := int64(len(mustJSON(sc.value)))
		for _, l := range libs {
			b.Run(sc.name+"/lib="+l.name, func(b *testing.B) {
				if _, err := l.marshal(sc.value); err != nil {
					b.Skip("unsupported: ", err)
				}
				b.SetBytes(size)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := l.marshal(sc.value); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkUnmarshal(b *testing.B) {
	for _, sc := range scenarios {
		data := mustJSON(sc.value)
		for _, l := range libs {
			b.Run(sc.name+"/lib="+l.name, func(b *testing.B) {
				if err := l.unmarshal(data, sc.fresh()); err != nil {
					b.Skip("unsupported: ", err)
				}
				b.SetBytes(int64(len(data)))
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if err := l.unmarshal(data, sc.fresh()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkValid(b *testing.B) {
	for _, sc := range scenarios {
		switch sc.name {
		case "Small_300B", "Medium_5KB", "Large_700KB", "StringHeavy", "NumericHeavy":
		default:
			continue
		}
		data := mustJSON(sc.value)
		for _, l := range libs {
			if l.valid == nil {
				continue
			}
			b.Run(sc.name+"/lib="+l.name, func(b *testing.B) {
				b.SetBytes(int64(len(data)))
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if !l.valid(data) {
						b.Fatal("invalid")
					}
				}
			})
		}
	}
}

// Concurrent marshal/unmarshal of the medium document on all cores.
func BenchmarkParallelMarshal(b *testing.B) {
	medium := NewOrder(7, 14)
	size := int64(len(mustJSON(&medium)))
	for _, l := range libs {
		b.Run("Medium_5KB/lib="+l.name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := l.marshal(&medium); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func BenchmarkParallelUnmarshal(b *testing.B) {
	medium := NewOrder(7, 14)
	data := mustJSON(&medium)
	for _, l := range libs {
		b.Run("Medium_5KB/lib="+l.name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					var o Order
					if err := l.unmarshal(data, &o); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

// Reusable-buffer and streaming APIs (no counterpart in most libraries, so
// these are reported against encoding/json only).
func BenchmarkAppendMarshal(b *testing.B) {
	medium := NewOrder(7, 14)
	size := int64(len(mustJSON(&medium)))
	b.Run("Medium_5KB/lib=std-Marshal", func(b *testing.B) {
		b.SetBytes(size)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			stdjson.Marshal(&medium)
		}
	})
	b.Run("Medium_5KB/lib=fastjson-AppendMarshal", func(b *testing.B) {
		buf := make([]byte, 0, 8192)
		b.SetBytes(size)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			buf, _ = fastjson.AppendMarshal(buf[:0], &medium)
		}
	})
}

func BenchmarkEncoder(b *testing.B) {
	medium := NewOrder(7, 14)
	size := int64(len(mustJSON(&medium)))
	b.Run("Medium_5KB/lib=std", func(b *testing.B) {
		var buf bytes.Buffer
		enc := stdjson.NewEncoder(&buf)
		b.SetBytes(size)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			buf.Reset()
			enc.Encode(&medium)
		}
	})
	b.Run("Medium_5KB/lib=fastjson", func(b *testing.B) {
		var buf bytes.Buffer
		enc := fastjson.NewEncoder(&buf)
		b.SetBytes(size)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			buf.Reset()
			enc.Encode(&medium)
		}
	})
}

func BenchmarkDecoder(b *testing.B) {
	// A stream of 200 newline-delimited small documents.
	var stream bytes.Buffer
	for i := 0; i < 200; i++ {
		u := NewSmallUser(i)
		stream.Write(mustJSON(&u))
		stream.WriteByte('\n')
	}
	data := stream.Bytes()
	b.Run("NDJSON_200xSmall/lib=std", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			dec := stdjson.NewDecoder(bytes.NewReader(data))
			for {
				var u SmallUser
				if dec.Decode(&u) != nil {
					break
				}
			}
		}
	})
	b.Run("NDJSON_200xSmall/lib=fastjson", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			dec := fastjson.NewDecoder(bytes.NewReader(data))
			for {
				var u SmallUser
				if dec.Decode(&u) != nil {
					break
				}
			}
		}
	})
}

// Field extraction without decoding the document.
func BenchmarkGet(b *testing.B) {
	medium := NewOrder(7, 14)
	data := mustJSON(&medium)
	b.Run("Medium_5KB/lib=std-Unmarshal", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var v struct {
				Payments []struct {
					TxnID string `json:"txn_id"`
				} `json:"payments"`
			}
			if err := stdjson.Unmarshal(data, &v); err != nil || v.Payments[1].TxnID == "" {
				b.Fatal(err)
			}
		}
	})
	b.Run("Medium_5KB/lib=fastjson-Get", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if v, err := fastjson.Get(data, "payments", "1", "txn_id"); err != nil || len(v) == 0 {
				b.Fatal(err)
			}
		}
	})
	b.Run("Medium_5KB/lib=sonic-Get", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if n, err := sonic.Get(data, "payments", 1, "txn_id"); err != nil || !n.Valid() {
				b.Fatal(err)
			}
		}
	})
	b.Run("Medium_5KB/lib=jsoniter-Get", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if a := jsoniter.Get(data, "payments", 1, "txn_id"); a.LastError() != nil {
				b.Fatal(a.LastError())
			}
		}
	})
}

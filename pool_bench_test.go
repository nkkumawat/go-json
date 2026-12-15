package fastjson

import (
	"strings"
	"testing"
)

// These benchmarks back the buffer-management decision documented in
// docs/ARCHITECTURE.md: Marshal encodes into a pooled buffer and copies the
// result out (one exact-size allocation), instead of growing a fresh buffer
// per call.

type poolBenchItem struct {
	SKU   string            `json:"sku"`
	Name  string            `json:"name"`
	Qty   int               `json:"qty"`
	Price float64           `json:"price"`
	Attrs map[string]string `json:"attrs,omitempty"`
}

type poolBenchDoc struct {
	ID    string          `json:"id"`
	Notes string          `json:"notes"`
	Items []poolBenchItem `json:"items"`
}

func poolBenchValue(items int) *poolBenchDoc {
	d := &poolBenchDoc{ID: "ORD-00000007", Notes: strings.Repeat("note ", 20)}
	for i := 0; i < items; i++ {
		d.Items = append(d.Items, poolBenchItem{SKU: "SKU-12345-01", Name: "Paneer Tikka Masala", Qty: i, Price: 249.5,
			Attrs: map[string]string{"spice": "medium"}})
	}
	return d
}

// marshalFresh encodes without any pooling: new state, buffer grown by append.
func marshalFresh(v any, initialCap int) ([]byte, error) {
	e := &encodeState{escapeHTML: true}
	return e.encodeAny(make([]byte, 0, initialCap), v)
}

func BenchmarkBufferStrategy(b *testing.B) {
	for _, tc := range []struct {
		name  string
		items int
	}{{"300B", 1}, {"5KB", 45}, {"100KB", 1000}} {
		v := poolBenchValue(tc.items)
		out, _ := Marshal(v)
		b.Run(tc.name+"/strategy=pooled+copy", func(b *testing.B) {
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				Marshal(v)
			}
		})
		b.Run(tc.name+"/strategy=fresh-grow", func(b *testing.B) {
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				marshalFresh(v, 0)
			}
		})
		b.Run(tc.name+"/strategy=fresh-1KB", func(b *testing.B) {
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				marshalFresh(v, 1024)
			}
		})
		b.Run(tc.name+"/strategy=fresh-exact", func(b *testing.B) {
			// Upper bound for any size-hint scheme: capacity known in advance.
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				marshalFresh(v, len(out))
			}
		})
		b.Run(tc.name+"/strategy=caller-buffer", func(b *testing.B) {
			buf := make([]byte, 0, len(out))
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				buf, _ = AppendMarshal(buf[:0], v)
			}
		})
	}
}

package fastjson_test

import (
	"fmt"
	"os"
	"strings"

	fastjson "github.com/nkkumawat/go-json"
)

type Address struct {
	City    string `json:"city"`
	Pincode string `json:"pincode,omitempty"`
}

type User struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitempty"`
	Address *Address `json:"address,omitempty"`
}

func ExampleMarshal() {
	u := User{ID: 7, Name: "Asha", Tags: []string{"gold"}, Address: &Address{City: "Bengaluru"}}
	b, err := fastjson.Marshal(u)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
	// Output: {"id":7,"name":"Asha","tags":["gold"],"address":{"city":"Bengaluru"}}
}

func ExampleUnmarshal() {
	var u User
	err := fastjson.Unmarshal([]byte(`{"id":7,"name":"Asha","address":{"city":"Bengaluru"}}`), &u)
	if err != nil {
		panic(err)
	}
	fmt.Println(u.ID, u.Name, u.Address.City)
	// Output: 7 Asha Bengaluru
}

func ExampleUnmarshal_dynamic() {
	var v map[string]any
	if err := fastjson.Unmarshal([]byte(`{"count":2,"items":["a","b"]}`), &v); err != nil {
		panic(err)
	}
	fmt.Println(v["count"], v["items"])
	// Output: 2 [a b]
}

// AppendMarshal reuses a caller-owned buffer, so steady-state encoding does
// not allocate at all.
func ExampleAppendMarshal() {
	buf := make([]byte, 0, 256)
	for i := int64(1); i <= 2; i++ {
		var err error
		buf, err = fastjson.AppendMarshal(buf[:0], User{ID: i, Name: "user"})
		if err != nil {
			panic(err)
		}
		fmt.Println(string(buf))
	}
	// Output:
	// {"id":1,"name":"user"}
	// {"id":2,"name":"user"}
}

func ExampleMarshalToString() {
	s, _ := fastjson.MarshalToString(map[string]int{"b": 2, "a": 1})
	fmt.Println(s)
	// Output: {"a":1,"b":2}
}

func ExampleUnmarshalFromString() {
	var u User
	_ = fastjson.UnmarshalFromString(`{"id":1,"name":"from string"}`, &u)
	fmt.Println(u.Name)
	// Output: from string
}

func ExampleOptions() {
	// Fast skips map-key sorting and HTML escaping.
	b, _ := fastjson.Fast.Marshal(map[string]string{"html": "<b>"})
	fmt.Println(string(b))

	// Decode options.
	strict := fastjson.Options{DisallowUnknownFields: true}
	var u User
	err := strict.Unmarshal([]byte(`{"id":1,"nmae":"typo"}`), &u)
	fmt.Println(err)
	// Output:
	// {"html":"<b>"}
	// json: unknown field "nmae"
}

func ExampleValid() {
	fmt.Println(fastjson.Valid([]byte(`{"a":[1,2,3]}`)), fastjson.Valid([]byte(`{"a":[1,2,3}`)))
	// Output: true false
}

func ExampleGet() {
	doc := []byte(`{"order":{"id":"ORD-1","items":[{"sku":"A1","qty":2},{"sku":"B7","qty":1}]}}`)

	raw, _ := fastjson.Get(doc, "order", "items", "1")
	fmt.Println(string(raw))

	sku, _ := fastjson.GetString(doc, "order", "items", "0", "sku")
	qty, _ := fastjson.GetInt64(doc, "order", "items", "0", "qty")
	fmt.Println(sku, qty)

	_, err := fastjson.Get(doc, "order", "missing")
	fmt.Println(err == fastjson.ErrNotFound)
	// Output:
	// {"sku":"B7","qty":1}
	// A1 2
	// true
}

func ExampleSet() {
	doc := []byte(`{"status":"NEW","meta":{}}`)
	doc, _ = fastjson.Set(doc, []byte(`"PAID"`), "status")
	doc, _ = fastjson.Set(doc, []byte(`42`), "meta", "attempt")
	doc, _ = fastjson.Delete(doc, "status")
	fmt.Println(string(doc))
	// Output: {"meta":{"attempt":42}}
}

func ExampleEncoder() {
	enc := fastjson.NewEncoder(os.Stdout)
	_ = enc.Encode(User{ID: 1, Name: "a"})
	_ = enc.Encode(User{ID: 2, Name: "b"})
	// Output:
	// {"id":1,"name":"a"}
	// {"id":2,"name":"b"}
}

func ExampleDecoder() {
	dec := fastjson.NewDecoder(strings.NewReader("{\"id\":1,\"name\":\"a\"}\n{\"id\":2,\"name\":\"b\"}\n"))
	for {
		var u User
		if err := dec.Decode(&u); err != nil {
			break // io.EOF at end of stream
		}
		fmt.Println(u.ID, u.Name)
	}
	// Output:
	// 1 a
	// 2 b
}

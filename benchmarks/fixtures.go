// Package benchmarks compares fastjson with encoding/json and the popular
// third-party JSON libraries on a set of representative payloads.
//
// It lives in its own module so the comparison libraries never become
// dependencies of the fastjson module itself.
package benchmarks

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// ---- Small: a typical API object (~300 bytes) -------------------------------

type SmallUser struct {
	ID        int64    `json:"id"`
	Username  string   `json:"username"`
	Email     string   `json:"email"`
	FullName  string   `json:"full_name"`
	Active    bool     `json:"active"`
	Verified  bool     `json:"verified"`
	Age       int      `json:"age"`
	Balance   float64  `json:"balance"`
	Roles     []string `json:"roles"`
	City      string   `json:"city"`
	Country   string   `json:"country"`
	Referrer  *string  `json:"referrer,omitempty"`
	LoginCnt  int32    `json:"login_count"`
	LastLogin int64    `json:"last_login_ts"`
}

func NewSmallUser(i int) SmallUser {
	return SmallUser{
		ID:        int64(1000000 + i),
		Username:  fmt.Sprintf("user_%06d", i),
		Email:     fmt.Sprintf("user%d@example.com", i),
		FullName:  "Asha Verma-Krishnan",
		Active:    i%2 == 0,
		Verified:  true,
		Age:       18 + i%60,
		Balance:   float64(i%100000) + 0.25,
		Roles:     []string{"customer", "beta", "gold"},
		City:      "Bengaluru",
		Country:   "IN",
		LoginCnt:  int32(i % 5000),
		LastLogin: 1765000000 + int64(i),
	}
}

// ---- Medium: an order document (~5 KB) ---------------------------------------

type Address struct {
	Line1    string  `json:"line1"`
	Line2    string  `json:"line2,omitempty"`
	City     string  `json:"city"`
	State    string  `json:"state"`
	Pincode  string  `json:"pincode"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Landmark *string `json:"landmark,omitempty"`
}

type Customer struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Phone   string  `json:"phone"`
	Email   string  `json:"email"`
	Address Address `json:"address"`
	Loyalty int     `json:"loyalty_points"`
}

type Item struct {
	SKU        string            `json:"sku"`
	Name       string            `json:"name"`
	Qty        int               `json:"qty"`
	UnitPrice  float64           `json:"unit_price"`
	Discount   float64           `json:"discount"`
	Tax        float64           `json:"tax"`
	Veg        bool              `json:"veg"`
	Addons     []string          `json:"addons"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type Payment struct {
	Method   string  `json:"method"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	TxnID    string  `json:"txn_id"`
	Captured bool    `json:"captured"`
}

type Order struct {
	ID          string            `json:"id"`
	Status      string            `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Customer    Customer          `json:"customer"`
	Items       []Item            `json:"items"`
	Payments    []Payment         `json:"payments"`
	Subtotal    float64           `json:"subtotal"`
	Total       float64           `json:"total"`
	Notes       string            `json:"notes"`
	Tags        []string          `json:"tags"`
	Metadata    map[string]string `json:"metadata"`
	RiderID     *int64            `json:"rider_id"`
	ETASeconds  int               `json:"eta_seconds"`
	Priority    uint8             `json:"priority"`
	Coordinates [2]float64        `json:"coordinates"`
}

func NewOrder(seed int, items int) Order {
	r := rand.New(rand.NewSource(int64(seed)))
	rider := int64(88000 + seed)
	lm := "Opposite the metro station, gate #2"
	o := Order{
		ID:        fmt.Sprintf("ORD-%08d", seed),
		Status:    "OUT_FOR_DELIVERY",
		CreatedAt: time.Date(2026, 12, 1, 10, 30, 15, 123456000, time.UTC).Add(time.Duration(seed) * time.Second),
		UpdatedAt: time.Date(2026, 12, 1, 10, 42, 1, 0, time.UTC).Add(time.Duration(seed) * time.Second),
		Customer: Customer{
			ID: int64(500000 + seed), Name: "Rohan Mehta", Phone: "+91-98xxxxxx10", Email: "rohan.m@example.com",
			Address: Address{Line1: "Flat 402, Lakeview Residency", Line2: "5th Cross, Indiranagar", City: "Bengaluru", State: "KA",
				Pincode: "560038", Lat: 12.9783692, Lng: 77.6408356, Landmark: &lm},
			Loyalty: 1240,
		},
		Subtotal:    0,
		Notes:       "Please ring the bell twice. Leave at the door if nobody answers; call \"security\" on arrival.\nNo cutlery needed.",
		Tags:        []string{"priority", "gold-member", "contactless", "repeat"},
		Metadata:    map[string]string{"app_version": "18.4.2", "platform": "ios", "experiment": "eta_v3", "session": "b7f1c2d9e0", "locale": "en-IN"},
		RiderID:     &rider,
		ETASeconds:  1260,
		Priority:    2,
		Coordinates: [2]float64{12.9715987, 77.5945627},
	}
	names := []string{"Paneer Tikka Masala", "Butter Naan (2 pcs)", "Hyderabadi Dum Biryani", "Masala Dosa", "Gulab Jamun", "Cold Coffee", "Veg Hakka Noodles", "Chole Bhature"}
	for i := 0; i < items; i++ {
		it := Item{
			SKU:       fmt.Sprintf("SKU-%05d-%02d", r.Intn(99999), i),
			Name:      names[r.Intn(len(names))],
			Qty:       1 + r.Intn(4),
			UnitPrice: float64(100+r.Intn(900)) + 0.5,
			Discount:  float64(r.Intn(50)),
			Tax:       float64(r.Intn(4000)) / 100,
			Veg:       r.Intn(2) == 0,
			Addons:    []string{"extra cheese", "no onion"},
		}
		if i%3 == 0 {
			it.Attributes = map[string]string{"spice": "medium", "portion": "regular"}
		}
		o.Subtotal += it.UnitPrice * float64(it.Qty)
		o.Items = append(o.Items, it)
	}
	o.Total = o.Subtotal * 1.05
	o.Payments = []Payment{
		{Method: "UPI", Amount: o.Total - 100, Currency: "INR", TxnID: "T2612011030151234", Captured: true},
		{Method: "WALLET", Amount: 100, Currency: "INR", TxnID: "W2612011030159876", Captured: true},
	}
	return o
}

// ---- Large: a page of orders (~0.7 MB) ---------------------------------------

type OrderPage struct {
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
	Total    int     `json:"total"`
	Orders   []Order `json:"orders"`
	Next     string  `json:"next"`
}

func NewOrderPage(n int) OrderPage {
	p := OrderPage{Page: 3, PageSize: n, Total: 98231, Next: "/v2/orders?page=4&cursor=eyJpZCI6MTIzNDU2fQ=="}
	for i := 0; i < n; i++ {
		p.Orders = append(p.Orders, NewOrder(i, 14))
	}
	return p
}

// ---- Deeply nested --------------------------------------------------------------

type Tree struct {
	Name     string  `json:"name"`
	Value    int     `json:"value"`
	Children []*Tree `json:"children,omitempty"`
	Next     *Tree   `json:"next,omitempty"`
}

// NewDeepTree builds a chain `depth` levels deep with a small fan-out at
// every level.
func NewDeepTree(depth int) *Tree {
	var root *Tree
	for i := depth; i > 0; i-- {
		root = &Tree{Name: fmt.Sprintf("level-%d", i), Value: i, Next: root,
			Children: []*Tree{{Name: "leaf-a", Value: i}, {Name: "leaf-b", Value: -i}}}
	}
	return root
}

// ---- Struct with many fields ------------------------------------------------------

type Wide struct {
	F01 string   `json:"field_01"`
	F02 int      `json:"field_02"`
	F03 float64  `json:"field_03"`
	F04 bool     `json:"field_04"`
	F05 string   `json:"field_05"`
	F06 int64    `json:"field_06"`
	F07 float64  `json:"field_07"`
	F08 bool     `json:"field_08"`
	F09 string   `json:"field_09"`
	F10 int32    `json:"field_10"`
	F11 string   `json:"field_11"`
	F12 int      `json:"field_12"`
	F13 float64  `json:"field_13"`
	F14 bool     `json:"field_14"`
	F15 string   `json:"field_15"`
	F16 int64    `json:"field_16"`
	F17 float64  `json:"field_17"`
	F18 bool     `json:"field_18"`
	F19 string   `json:"field_19"`
	F20 uint32   `json:"field_20"`
	F21 string   `json:"field_21"`
	F22 int      `json:"field_22"`
	F23 float64  `json:"field_23"`
	F24 bool     `json:"field_24"`
	F25 string   `json:"field_25"`
	F26 int64    `json:"field_26"`
	F27 float64  `json:"field_27"`
	F28 bool     `json:"field_28"`
	F29 string   `json:"field_29"`
	F30 uint64   `json:"field_30"`
	F31 string   `json:"field_31"`
	F32 int      `json:"field_32"`
	F33 float64  `json:"field_33"`
	F34 bool     `json:"field_34"`
	F35 string   `json:"field_35"`
	F36 int64    `json:"field_36"`
	F37 float64  `json:"field_37"`
	F38 bool     `json:"field_38"`
	F39 string   `json:"field_39"`
	F40 int16    `json:"field_40"`
	F41 *string  `json:"field_41"`
	F42 *int     `json:"field_42"`
	F43 []int    `json:"field_43"`
	F44 []string `json:"field_44"`
	F45 uint8    `json:"field_45"`
	F46 string   `json:"field_46,omitempty"`
	F47 int      `json:"field_47,omitempty"`
	F48 float32  `json:"field_48"`
	F49 string   `json:"field_49"`
	F50 int      `json:"field_50"`
}

func NewWide() Wide {
	s, n := "pointer value", 42
	return Wide{
		"alpha", 1, 1.5, true, "bravo charlie", 1 << 40, 3.14159, false, "delta", -7,
		"echo foxtrot golf", 123456, 2.718281828, true, "hotel", -1 << 50, 0.001, false, "india", 4000000000,
		"juliet", 99, 100, true, "kilo lima mike november", 77, 1e-5, false, "oscar", 1 << 63,
		"papa", 31, 6.02e23, true, "quebec", 36, 37.5, false, "romeo sierra", -40,
		&s, &n, []int{1, 2, 3, 4, 5}, []string{"x", "y", "z"}, 255, "", 0, 48.25, "tango uniform victor", 50,
	}
}

// ---- String heavy -----------------------------------------------------------------

type Article struct {
	Title    string   `json:"title"`
	Author   string   `json:"author"`
	Body     string   `json:"body"`
	Comments []string `json:"comments"`
	Slug     string   `json:"slug"`
}

type Articles struct {
	Items []Article `json:"items"`
}

func NewArticles(n int) Articles {
	lorem := "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. "
	mixed := "He said \"hello\" & left <quickly>.\nNext line\twith a tab; path C:\\temp\\file. Unicode: café, naïve, 東京, दिल्ली, emoji 🍕. "
	var a Articles
	for i := 0; i < n; i++ {
		body := strings.Repeat(lorem, 6)
		if i%4 == 0 {
			body += mixed + strings.Repeat(lorem, 2)
		}
		a.Items = append(a.Items, Article{
			Title:    fmt.Sprintf("Article number %d: on the performance of text processing", i),
			Author:   "Priya Ramanathan",
			Body:     body,
			Comments: []string{lorem, "Great read!", mixed, strings.Repeat("plain ascii comment text ", 8)},
			Slug:     fmt.Sprintf("article-number-%d-on-the-performance-of-text-processing", i),
		})
	}
	return a
}

// ---- Numeric heavy ----------------------------------------------------------------

type Metrics struct {
	Timestamps []int64     `json:"timestamps"`
	Counts     []int       `json:"counts"`
	Values     []float64   `json:"values"`
	Ratios     []float32   `json:"ratios"`
	Matrix     [][]float64 `json:"matrix"`
	Histogram  []uint32    `json:"histogram"`
	P50        float64     `json:"p50"`
	P99        float64     `json:"p99"`
	Max        int64       `json:"max"`
}

func NewMetrics(n int) Metrics {
	r := rand.New(rand.NewSource(7))
	m := Metrics{P50: 12.5, P99: 480.125, Max: 1 << 40}
	for i := 0; i < n; i++ {
		m.Timestamps = append(m.Timestamps, 1765000000000+int64(i)*1000)
		m.Counts = append(m.Counts, r.Intn(100000)-5000)
		m.Values = append(m.Values, r.NormFloat64()*1000)
		m.Ratios = append(m.Ratios, r.Float32())
		m.Histogram = append(m.Histogram, r.Uint32())
	}
	for i := 0; i < 20; i++ {
		row := make([]float64, 20)
		for j := range row {
			row[j] = float64(r.Intn(100000)) / 100 // short decimals, like prices
		}
		m.Matrix = append(m.Matrix, row)
	}
	return m
}

package mdr

import "testing"

// Hazard 5 / trap 25: a comma is only a well-formed thousands separator.
func TestParseScaled(t *testing.T) {
	ok := map[string]int64{
		"12": 12, "1,000": 1000, "1,00,000": 100000, "100,000": 100000, "10,00,000": 1000000, "1,234,567": 1234567,
	}
	for in, want := range ok {
		if got, err := ParseScaled(in, 0); err != nil || got != want {
			t.Errorf("%q: %d %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "1,00,00", "80,50", "12.5", "", "-3", "1,000,00,000", "1234,567", "abc", ",100"} {
		if got, err := ParseScaled(in, 0); err == nil {
			t.Errorf("%q accepted as %d", in, got)
		}
	}
	rupees := map[string]int64{"3,000": 300000, "3000.5": 300050, "Rs 3,000.00": 300000, "₹60": 6000}
	for in, want := range rupees {
		if got, err := ParseScaled(in, 2); err != nil || got != want {
			t.Errorf("rupees %q: %d %v, want %d", in, got, err, want)
		}
	}
	if _, err := ParseScaled("3,000.505", 2); err == nil {
		t.Error("three decimals accepted for rupees")
	}
}

// Every value the tool writes into an input reads back through the parser.
func TestFormatRoundTrips(t *testing.T) {
	for _, p := range []int64{0, 5, 6000, 300000, 12345678, 1000000000} {
		if got, err := ParseScaled(FormatRupees(p), 2); err != nil || got != p {
			t.Errorf("rupees %d -> %q -> %d %v", p, FormatRupees(p), got, err)
		}
	}
	for _, q := range []int64{1, 999, 1000, 100000, 1234567} {
		if got, err := ParseScaled(FormatQty(q), 0); err != nil || got != q {
			t.Errorf("qty %d -> %q -> %d %v", q, FormatQty(q), got, err)
		}
	}
	if FormatRupees(336000) != "3,360.00" || FormatQty(100000) != "1,00,000" {
		t.Fatal("format")
	}
}

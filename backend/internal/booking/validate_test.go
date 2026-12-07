package booking

import "testing"

func TestNormalizePhone(t *testing.T) {
	valid := map[string]string{
		"9876543210":       "9876543210",
		"98765 43210":      "9876543210",
		"+91 98765-43210":  "9876543210",
		"919876543210":     "9876543210",
		"09876543210":      "9876543210",
		"(987) 654-3210":   "9876543210",
		" 6000000000 ":     "6000000000",
	}
	for in, want := range valid {
		got, err := NormalizePhone(in)
		if err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	invalid := []string{"", "12345", "98765432101234", "5876543210", "98765abc10", "+1 415 555 0100"}
	for _, in := range invalid {
		if got, err := NormalizePhone(in); err == nil {
			t.Errorf("NormalizePhone(%q) = %q; want an error", in, got)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	if got, err := NormalizeName("  Asha   Rao "); err != nil || got != "Asha Rao" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, in := range []string{"", " ", "A"} {
		if _, err := NormalizeName(in); err == nil {
			t.Errorf("NormalizeName(%q) should fail", in)
		}
	}
}

func TestValidateSeatSelection(t *testing.T) {
	cases := []struct {
		name  string
		seats []int64
		ok    bool
	}{
		{"one seat", []int64{1}, true},
		{"several seats", []int64{1, 2, 3}, true},
		{"max seats", []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, true},
		{"empty", nil, false},
		{"too many", []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, false},
		{"duplicate", []int64{4, 5, 4}, false},
		{"non-positive id", []int64{0}, false},
	}
	for _, c := range cases {
		err := ValidateSeatSelection(c.seats)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestIsValidBookingID(t *testing.T) {
	if !IsValidBookingID("3f2b8c1e-9a4d-4c2b-8e1f-0a1b2c3d4e5f") {
		t.Error("valid uuid rejected")
	}
	for _, id := range []string{"", "abc", "3f2b8c1e9a4d4c2b8e1f0a1b2c3d4e5f", "'; DROP TABLE bookings;--"} {
		if IsValidBookingID(id) {
			t.Errorf("%q accepted", id)
		}
	}
}

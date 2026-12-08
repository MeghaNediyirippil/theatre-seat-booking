package catalog

import "testing"

func TestValidatePosterURL(t *testing.T) {
	ok := []string{"", "https://example.com/p.jpg", "http://cdn.example.com/a/b.png?x=1", "/posters/thudarum.jpg"}
	for _, in := range ok {
		if _, err := validatePosterURL(in); err != nil {
			t.Errorf("validatePosterURL(%q) = %v, want ok", in, err)
		}
	}
	bad := []string{"javascript:alert(1)", "data:image/png;base64,xx", "//evil.com/x.jpg", "posters/x.jpg", "ftp://x.com/a.jpg", "https://"}
	for _, in := range bad {
		if _, err := validatePosterURL(in); err == nil {
			t.Errorf("validatePosterURL(%q) accepted, want error", in)
		}
	}
	if p, _ := validatePosterURL("   "); p != nil {
		t.Errorf("blank poster should be nil, got %q", *p)
	}
}

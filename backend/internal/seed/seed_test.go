package seed

import "testing"

func TestPosterSlug(t *testing.T) {
	cases := map[string]string{
		"Lokah Chapter 1: Chandra": "lokah-chapter-1-chandra",
		"L2: Empuraan":             "l2-empuraan",
		"Hail Mary":                "hail-mary",
		"Many Many Happy Returns!": "many-many-happy-returns",
	}
	for in, want := range cases {
		if got := PosterSlug(in); got != want {
			t.Errorf("PosterSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

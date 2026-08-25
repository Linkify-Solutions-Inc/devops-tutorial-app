package contacts

import "testing"

func TestGreeting(t *testing.T) {
	cases := []struct {
		name  string
		style string
		want  string
	}{
		{"Fatima", "casual", "Hey Fatima!"},
		{"Fatima", "formal", "Dear Fatima, welcome aboard."},
		// Unknown styles fall back to the casual phrasing rather than failing.
		{"Fatima", "surprising-new-style", "Hey Fatima!"},
	}

	for _, tc := range cases {
		if got := Greeting(tc.name, tc.style); got != tc.want {
			t.Errorf("Greeting(%q, %q) = %q, want %q", tc.name, tc.style, got, tc.want)
		}
	}
}

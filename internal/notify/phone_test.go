package notify

import "testing"

func TestNormalizeGHPhone(t *testing.T) {
	cases := map[string]string{
		"0552148347":    "233552148347",
		"+233552148347": "233552148347",
		"233552148347":  "233552148347",
		"552148347":     "233552148347",
		"bad":           "",
	}
	for in, want := range cases {
		if got := NormalizeGHPhone(in); got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}

package update

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.0", true},
		{"v0.10.0", "0.9.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.2.0", false},
		{"1.0.0", "1.0.0-beta.2", true},
		{"1.0.0-beta.10", "1.0.0-beta.2", true},
		{"1.0.0-beta", "1.0.0-alpha", true},
		{"0.1.0", "dev", true},
		{"dev", "0.1.0", false},
		{"garbage", "dev", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

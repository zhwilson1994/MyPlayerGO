package service

import "testing"

func TestEOFJump(t *testing.T) {
	const dur = 100.0
	cases := []struct {
		name     string
		prev, pos float64
		want     bool
	}{
		{"step back to the start is no jump", 60, 0, false},
		{"reaching the end from the middle", 60, 100, true},
		{"already at the end before", 96, 100, false},
		{"just under the share", 94.9, 100, true},
		{"ended normally after the share", 95.1, 100, false},
		{"start is a jump too", 0, 100, true},
		{"no duration", 60, 0, false},
	}
	for _, c := range cases {
		if got := eofJump(c.prev, c.pos, dur); got != c.want {
			t.Errorf("%s: eofJump(%v, %v) = %v, want %v", c.name, c.prev, c.pos, got, c.want)
		}
	}
}

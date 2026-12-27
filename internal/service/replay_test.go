package service

import (
	"testing"

	"github.com/WhiteBr1ck/MyPlayerGO/internal/mpv"
)

func TestWithReplay(t *testing.T) {
	// A programme 15:00-17:00 (7200 s), the address loaded from 16:00 (3600 s in).
	s := withReplay(mpv.LiveSnapshot{
		Live: true, Replay: true,
		ReplayStartMs: 0, ReplayStopMs: 7200 * 1000,
		ReplayFromMs: 3600 * 1000, TimePos: 30,
	})
	if s.Duration != 7200 || s.TimePos != 3630 {
		t.Errorf("after seek start: duration %v, timePos %v", s.Duration, s.TimePos)
	}
	s = withReplay(mpv.LiveSnapshot{Live: true, Replay: true, ReplayStartMs: 0, ReplayStopMs: 7200 * 1000, TimePos: 10})
	if s.Duration != 7200 || s.TimePos != 10 {
		t.Errorf("from the start: duration %v, timePos %v", s.Duration, s.TimePos)
	}
	// A live channel and a normal file are left alone.
	if x := withReplay(mpv.LiveSnapshot{Live: true, TimePos: 5}); x.Duration != 0 || x.TimePos != 5 {
		t.Errorf("live changed: %+v", x)
	}
	if x := withReplay(mpv.LiveSnapshot{Duration: 100, TimePos: 5}); x.Duration != 100 || x.TimePos != 5 {
		t.Errorf("file changed: %+v", x)
	}
}

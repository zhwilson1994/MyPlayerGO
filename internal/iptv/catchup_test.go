package iptv

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseM3UCatchup(t *testing.T) {
	src := "#EXTM3U\n" +
		"#EXTINF:-1 tvg-id=\"c1\" catchup=\"default\" catchup-days=\"7\" catchup-source=\"http://h/p?playseek={start}-{end}\",CCTV1\n" +
		"http://h/live/1.m3u8\n" +
		"#EXTINF:-1 catchup=\"append\" catchup-source=\"?playseek=${(b)yyyyMMddHHmmss}-${(e)yyyyMMddHHmmss}\",CCTV2\n" +
		"http://h/live/2.m3u8\n"
	pl, err := ParseM3U(strings.NewReader(src), "s1")
	if err != nil || len(pl.Channels) != 2 {
		t.Fatalf("parse: %v, %d channels", err, len(pl.Channels))
	}
	a, b := pl.Channels[0], pl.Channels[1]
	if a.Catchup != "default" || a.CatchupDays != 7 || a.CatchupSource != "http://h/p?playseek={start}-{end}" {
		t.Errorf("channel 1 catchup: %+v", a)
	}
	if b.Catchup != "append" || !strings.Contains(b.CatchupSource, "yyyyMMddHHmmss") {
		t.Errorf("channel 2 catchup: %+v", b)
	}
	if got := a.ReplayDays(); got != MaxCatchupDays {
		t.Errorf("ReplayDays %d, want %d", got, MaxCatchupDays)
	}
}

func TestReplayDays(t *testing.T) {
	pltv := "http://10.1.1.1/PLTV/88888888/224/3221225703/1000.smil/index.m3u8?fmt=ts2hls&x=1"
	cases := []struct {
		name string
		c    Channel
		want int
	}{
		{"plain channel", Channel{URL: "http://h/live.m3u8"}, 0},
		{"huawai unicast without tags", Channel{URL: pltv}, MaxCatchupDays},
		{"tvod unicast", Channel{URL: "http://h/TVOD/88888888/x.m3u8"}, MaxCatchupDays},
		{"explicit source", Channel{URL: "http://h/a", CatchupSource: "?playseek={start}-{end}"}, MaxCatchupDays},
		{"explicit days", Channel{URL: "http://h/a", CatchupSource: "?playseek={start}-{end}", CatchupDays: 2}, 2},
		{"days capped", Channel{URL: "http://h/a", CatchupSource: "?p={start}", CatchupDays: 30}, MaxCatchupDays},
		{"disabled", Channel{URL: pltv, Catchup: "none"}, 0},
		{"gateway rtsp pltv", Channel{URL: "http://172.16.109.1:5141/PLTV/rtsp/222.68.211.94:554/SHDXFH_live/0001"}, MaxCatchupDays},
	}
	for _, x := range cases {
		if got := x.c.ReplayDays(); got != x.want {
			t.Errorf("%s: ReplayDays = %d, want %d", x.name, got, x.want)
		}
	}
}

func TestCatchupURL(t *testing.T) {
	start := time.Date(2026, 12, 25, 15, 0, 0, 0, time.Local)
	stop := time.Date(2026, 12, 25, 17, 0, 0, 0, time.Local)
	sm, em := start.UnixMilli(), stop.UnixMilli()
	local := func(t time.Time) string { return t.In(time.Local).Format("20060102150405") }
	utc := func(t time.Time) string { return t.In(time.UTC).Format("20060102150405") }

	cases := []struct {
		name string
		c    Channel
		want string
		ok   bool
	}{
		{
			"huawai auto playseek on existing query",
			Channel{URL: "http://10.1.1.1/PLTV/88888888/224/1/x.smil/index.m3u8?fmt=ts2hls&x=1"},
			"http://10.1.1.1/PLTV/88888888/224/1/x.smil/index.m3u8?fmt=ts2hls&x=1&playseek=" + local(start) + "-" + local(stop),
			true,
		},
		{
			"huawai auto playseek without query",
			Channel{URL: "http://172.16.109.1:5141/PLTV/rtsp/1.2.3.4:554/SHDXFH_live/0001"},
			"http://172.16.109.1:5141/PLTV/rtsp/1.2.3.4:554/SHDXFH_live/0001?playseek=" + local(start) + "-" + local(stop),
			true,
		},
		{
			"append template with query",
			Channel{URL: "http://h/live.m3u8?token=a", Catchup: "append", CatchupSource: "?playseek=${(b)yyyyMMddHHmmss}-${(e)yyyyMMddHHmmss}"},
			"http://h/live.m3u8?token=a&playseek=" + local(start) + "-" + local(stop),
			true,
		},
		{
			"full url template",
			Channel{URL: "http://h/live.m3u8", CatchupSource: "http://h/replay?start={utc:YmdHMS}&stop={utcend:YmdHMS}"},
			"http://h/replay?start=" + utc(start) + "&stop=" + utc(stop),
			true,
		},
		{
			"unix timestamp template",
			Channel{URL: "http://h/live.m3u8", CatchupSource: "?playseek=${(b)timestamp}-${(e)timestamp}"},
			"http://h/live.m3u8?playseek=" + itoa(start.Unix()) + "-" + itoa(stop.Unix()),
			true,
		},
		{
			"utc unix template",
			Channel{URL: "http://h/live.m3u8", CatchupSource: "?utc={utc}&utcend={utcend}"},
			"http://h/live.m3u8?utc=" + itoa(start.Unix()) + "&utcend=" + itoa(stop.Unix()),
			true,
		},
		{
			"kodi date template",
			Channel{URL: "http://h/live.m3u8", CatchupSource: "?t={Y}-{m}-{d}T{H}:{M}:{S}"},
			"http://h/live.m3u8?t=" + start.In(time.Local).Format("2006-01-02T15:04:05"),
			true,
		},
		{
			"no catchup",
			Channel{URL: "http://h/live.m3u8"},
			"",
			false,
		},
		{
			"bad template without time",
			Channel{URL: "http://h/live.m3u8", CatchupSource: "?static=1"},
			"",
			false,
		},
	}
	for _, x := range cases {
		got, ok := x.c.CatchupURL(sm, em)
		if ok != x.ok || got != x.want {
			t.Errorf("%s:\n got  %q (%v)\n want %q (%v)", x.name, got, ok, x.want, x.ok)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestReplayGuideAndNext(t *testing.T) {
	now := time.Now().UnixMilli()
	day := int64(24 * 3600 * 1000)
	c := Channel{ID: "ch1", SourceID: "s", Name: "CCTV1", Number: 1, URL: "http://h/PLTV/1/x.m3u8"}
	key := GuideKey(c)
	progs := []Programme{
		{Title: "old", Start: now - 6*day, Stop: now - 6*day + 3600000},
		{Title: "p1", Start: now - 3*day, Stop: now - 3*day + 3600000},
		{Title: "p2", Start: now - 3*day + 3600000, Stop: now - 3*day + 7200000},
		{Title: "now", Start: now - 60000, Stop: now + 3540000},
		{Title: "next", Start: now + 3540000, Stop: now + 7140000},
	}
	m := &Manager{
		state:     State{Sources: []Source{{ID: "s"}}},
		playlists: map[string]Playlist{"s": {Channels: []Channel{c}}},
		guides:    map[string]Guide{"s": {Programmes: map[string][]Programme{key: progs}}},
	}
	info, ok := m.ReplayInfo("ch1")
	if !ok || !info.Catchup || info.Days != MaxCatchupDays {
		t.Fatalf("ReplayInfo: %+v %v", info, ok)
	}
	for _, p := range info.Programmes {
		if p.Title == "old" {
			t.Errorf("programme older than the replay days is listed: %+v", p)
		}
	}
	if len(info.Programmes) != 4 {
		t.Errorf("programmes: %d, want 4", len(info.Programmes))
	}
	if p, ok := m.Programme("ch1", progs[2].Start); !ok || p.Title != "p2" {
		t.Errorf("Programme: %+v %v", p, ok)
	}
	if n, ok := m.NextProgramme("ch1", progs[2].Start); !ok || n.Title != "now" {
		t.Errorf("NextProgramme: %+v %v", n, ok)
	}
	if _, ok := m.NextProgramme("ch1", progs[4].Start); ok {
		t.Errorf("NextProgramme after the last programme should not exist")
	}
	if _, ok := m.ReplayInfo("nope"); ok {
		t.Errorf("unknown channel exists")
	}
}

func TestReplaySinceMs(t *testing.T) {
	y, m, d := 2026, time.December, 27
	now := time.Date(y, m, d, 20, 30, 0, 0, time.Local)
	since := ReplaySinceMs(MaxCatchupDays, now.UnixMilli())
	want := time.Date(y, m, 22, 0, 0, 0, 0, time.Local)
	if since != want.UnixMilli() {
		t.Fatalf("since %v, want %v", time.UnixMilli(since), want)
	}
	// The whole of the oldest day is inside: today plus five days before it.
	start := time.Date(y, m, 22, 0, 30, 0, 0, time.Local).UnixMilli()
	c := Channel{ID: "c", SourceID: "s", TvgID: "1", TvgName: "CCTV-1", URL: "http://h/PLTV/1/x.m3u8"}
	mgr := &Manager{
		state:     State{Sources: []Source{{ID: "s"}}},
		playlists: map[string]Playlist{"s": {Channels: []Channel{c}}},
		guides: map[string]Guide{"s": {Programmes: map[string][]Programme{GuideKey(c): {
			{Title: "before", Start: start - 60*60*1000, Stop: start},
			{Title: "oldest-morning", Start: start, Stop: start + 30*60*1000},
			{Title: "today", Start: now.UnixMilli(), Stop: now.UnixMilli() + 30*60*1000},
		}}}},
	}
	info, ok := mgr.ReplayInfo(c.ID)
	if !ok || info.Days != MaxCatchupDays || len(info.Programmes) != 2 {
		t.Fatalf("ReplayInfo: %+v ok=%v", info, ok)
	}
	if info.Programmes[0].Title != "oldest-morning" {
		t.Fatalf("oldest morning dropped: %+v", info.Programmes)
	}
}

package iptv

import (
	"strings"
	"testing"
	"time"
)

// Guides name CCTV channels by their short id ("CCTV15") while unicast
// playlists write "CCTV-15音乐", "CCTV-5+体育赛事" or "东方卫视4K": the
// guide must still find them, without mixing CCTV5 with CCTV5+, or CCTV4
// with CCTV4K.
func TestGuideMatchesCCTVNames(t *testing.T) {
	m3u := "#EXTM3U\n" +
		"#EXTINF:-1 tvg-id=\"16\" tvg-name=\"CCTV-15音乐\",CCTV-15音乐\nhttp://h/1\n" +
		"#EXTINF:-1 tvg-id=\"5\" tvg-name=\"CCTV-5体育\",CCTV-5体育\nhttp://h/2\n" +
		"#EXTINF:-1 tvg-name=\"CCTV-5+体育赛事\",CCTV-5+体育赛事\nhttp://h/3\n" +
		"#EXTINF:-1 tvg-id=\"4\" tvg-name=\"CCTV-4中文国际\",CCTV-4中文国际\nhttp://h/4\n" +
		"#EXTINF:-1 tvg-name=\"CCTV-4K\",CCTV-4K\nhttp://h/5\n" +
		"#EXTINF:-1 tvg-name=\"东方卫视4K\",东方卫视4K\nhttp://h/6\n" +
		"#EXTINF:-1 tvg-name=\"中国教育1台\",CETV1\nhttp://h/7\n"
	pl, err := ParseM3U(strings.NewReader(m3u), "s")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	at := func(d time.Duration) string { return now.Add(d).Format("20060102150405 -0700") }
	xml := "<tv>\n" +
		"<channel id=\"CCTV15\"><display-name>CCTV15</display-name></channel>\n" +
		"<channel id=\"CCTV5\"><display-name>CCTV5</display-name></channel>\n" +
		"<channel id=\"CCTV5+\"><display-name>CCTV5plus</display-name></channel>\n" +
		"<channel id=\"CCTV4\"><display-name>CCTV4</display-name></channel>\n" +
		"<channel id=\"CCTV4K\"><display-name>CCTV4K</display-name></channel>\n" +
		"<channel id=\"东方卫视\"><display-name>东方卫视</display-name></channel>\n" +
		"<channel id=\"CETV1\"><display-name>CETV1</display-name></channel>\n" +
		"<programme channel=\"CCTV15\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>音乐</title></programme>\n" +
		"<programme channel=\"CCTV5\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>体育</title></programme>\n" +
		"<programme channel=\"CCTV5+\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>赛事</title></programme>\n" +
		"<programme channel=\"CCTV4\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>国际</title></programme>\n" +
		"<programme channel=\"CCTV4K\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>超高清</title></programme>\n" +
		"<programme channel=\"东方卫视\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>东方</title></programme>\n" +
		"<programme channel=\"CETV1\" start=\"" + at(-time.Hour) + "\" stop=\"" + at(time.Hour) + "\"><title>教育</title></programme>\n" +
		"</tv>\n"
	g, err := ParseXMLTV(strings.NewReader(xml), WantFor(pl.Channels), now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{state: State{Sources: []Source{{ID: "s"}}}, playlists: map[string]Playlist{"s": pl}, guides: map[string]Guide{"s": g}}
	want := []string{"音乐", "体育", "赛事", "国际", "超高清", "东方", "教育"}
	for i, c := range pl.Channels {
		list := m.guideForLocked(c)
		if len(list) != 1 || list[0].Title != want[i] {
			t.Errorf("%s (tvg-name %q): %v, want title %q", c.Name, c.TvgName, list, want[i])
		}
	}
}

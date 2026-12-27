package iptv

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"io"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Programme is one entry of the guide.
type Programme struct {
	Title    string `json:"title"`
	Desc     string `json:"desc,omitempty"`
	Category string `json:"category,omitempty"`
	Start    int64  `json:"start"` // unix ms
	Stop     int64  `json:"stop"`  // unix ms
}

// Guide holds the programmes of the channels a playlist has, keyed by the
// channel's guide key (see GuideKey), sorted by start.
type Guide struct {
	Programmes map[string][]Programme `json:"programmes"`
	From       int64                  `json:"from"`
	To         int64                  `json:"to"`
}

// GuideKey is how a channel finds its programmes: its tvg-id, else its
// normalised name (lower case, letters and digits only).
func GuideKey(c Channel) string {
	if c.TvgID != "" {
		return "id:" + strings.ToLower(c.TvgID)
	}
	return "nm:" + normName(firstNonEmpty(c.TvgName, c.Name))
}

func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '+':
			// CCTV5+ and CCTV5plus are the same channel; CCTV5 is another.
			b.WriteString("plus")
		}
	}
	return b.String()
}

// nameVariants lists the normalised names a channel can be found by in a
// guide: the full name, the name without a quality suffix (????4K ->
// ????) and the short channel name (CCTV-15?? -> cctv15,
// CCTV-5+???? -> cctv5plus). Guides often know "CCTV15" while the
// playlist says "CCTV-15??".
func nameVariants(s string) []string {
	var out []string
	add := func(v string) {
		if v == "" || slices.Contains(out, v) {
			return
		}
		out = append(out, v)
	}
	add(normName(s))
	for i := 0; i < len(out); i++ {
		c := out[i]
		for _, suf := range []string{"4k", "8k", "uhd", "???", "??", "??", "hd"} {
			if !strings.HasSuffix(c, suf) || len(c) <= len(suf) {
				continue
			}
			t := strings.TrimSuffix(c, suf)
			// "cctv" from "CCTV-4K" is no channel of its own.
			if isASCII(t) && len(t) <= 5 {
				continue
			}
			add(t)
		}
	}
	for i := 0; i < len(out); i++ {
		if core := channelCore(out[i]); core != "" {
			add(core)
		}
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// channelCore is the short name of a CCTV/CETV/... channel: the prefix, its
// number, a trailing plus or the 4K/8K mark.
func channelCore(n string) string {
	for _, pre := range []string{"cctv", "cetv", "cgtn", "cgtv", "cdtv", "sctv", "brtv"} {
		if !strings.HasPrefix(n, pre) {
			continue
		}
		rest := n[len(pre):]
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i == 0 {
			return ""
		}
		if strings.HasPrefix(rest[i:], "plus") {
			i += 4
		}
		if i < len(rest) && rest[i] == 'k' && i <= 3 {
			i++
		}
		return pre + rest[:i]
	}
	return ""
}

// GuideWant lists what the parser keeps: the playlist's guide keys.
type GuideWant struct {
	ids   map[string]bool // lower-cased tvg-ids
	names map[string]bool // normalised names
}

// WantFor builds the filter for a playlist's channels.
func WantFor(chs []Channel) GuideWant {
	w := GuideWant{ids: map[string]bool{}, names: map[string]bool{}}
	for _, c := range chs {
		if c.TvgID != "" {
			low := strings.ToLower(c.TvgID)
			w.ids[low] = true
			// iptv-org ids name a feed after "@" ("Wonder.uk@SD"); guides
			// usually carry the bare channel id.
			if base, _, ok := strings.Cut(low, "@"); ok && base != "" {
				w.ids[base] = true
			}
		}
		for _, nm := range []string{c.TvgName, c.Name} {
			for _, v := range nameVariants(nm) {
				w.names[v] = true
			}
		}
	}
	return w
}

// maxPerChannel bounds one channel's entries (a window of a day rarely has
// more than ~60).
const maxPerChannel = 2000

// ParseXMLTV stream-reads an XMLTV guide (plain or gzip, told apart by its
// first bytes) and keeps only the wanted channels' programmes that overlap
// [from, to]. Memory stays bounded by the playlist's size, not the file's.
func ParseXMLTV(r io.Reader, want GuideWant, from, to time.Time) (Guide, error) {
	br := bufio.NewReaderSize(r, 256*1024)
	if magic, err := br.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return Guide{}, err
		}
		defer zr.Close()
		br = bufio.NewReaderSize(zr, 256*1024)
	}
	g := Guide{Programmes: map[string][]Programme{}, From: from.UnixMilli(), To: to.UnixMilli()}
	fromMs, toMs := from.UnixMilli(), to.UnixMilli()

	// XMLTV channel id -> the playlist key it serves.
	alias := map[string]string{}
	keyFor := func(xmlID string) string {
		if k, ok := alias[xmlID]; ok {
			return k
		}
		low := strings.ToLower(xmlID)
		if want.ids[low] {
			return "id:" + low
		}
		for _, v := range nameVariants(xmlID) {
			if want.names[v] {
				return "nm:" + v
			}
		}
		return ""
	}

	dec := xml.NewDecoder(br)
	dec.Strict = false
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			// A truncated or slightly broken file: keep what was read.
			if len(g.Programmes) > 0 {
				break
			}
			return g, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "channel":
			var ch struct {
				ID    string   `xml:"id,attr"`
				Names []string `xml:"display-name"`
			}
			if err := dec.DecodeElement(&ch, &se); err != nil {
				continue
			}
			low := strings.ToLower(ch.ID)
			// A channel the playlist names by id needs no alias; by name, the
			// guide's display names (or its id) map it.
			if want.ids[low] {
				alias[ch.ID] = "id:" + low
				continue
			}
			for _, nm := range append(ch.Names, ch.ID) {
				matched := ""
				for _, v := range nameVariants(nm) {
					if want.names[v] {
						matched = v
						break
					}
				}
				if matched != "" {
					alias[ch.ID] = "nm:" + matched
					break
				}
			}
		case "programme":
			chID := attr(se, "channel")
			key := keyFor(chID)
			if key == "" {
				_ = dec.Skip()
				continue
			}
			start, ok1 := parseXMLTVTime(attr(se, "start"))
			stop, ok2 := parseXMLTVTime(attr(se, "stop"))
			if !ok1 {
				_ = dec.Skip()
				continue
			}
			if !ok2 || stop <= start {
				stop = start + int64(30*time.Minute/time.Millisecond)
			}
			if stop < fromMs || start > toMs {
				_ = dec.Skip()
				continue
			}
			var p struct {
				Titles []langText `xml:"title"`
				Descs  []langText `xml:"desc"`
				Cats   []langText `xml:"category"`
			}
			if err := dec.DecodeElement(&p, &se); err != nil {
				continue
			}
			list := g.Programmes[key]
			if len(list) >= maxPerChannel {
				continue
			}
			g.Programmes[key] = append(list, Programme{
				Title:    strings.TrimSpace(pick(p.Titles)),
				Desc:     clip(strings.TrimSpace(pick(p.Descs)), 600),
				Category: strings.TrimSpace(pick(p.Cats)),
				Start:    start,
				Stop:     stop,
			})
		}
	}
	for k, list := range g.Programmes {
		sort.Slice(list, func(i, j int) bool { return list[i].Start < list[j].Start })
		// Programmes without a stop end where the next one starts.
		for i := 0; i+1 < len(list); i++ {
			if list[i].Stop > list[i+1].Start && list[i+1].Start > list[i].Start {
				list[i].Stop = list[i+1].Start
			}
		}
		g.Programmes[k] = mergeMidnight(dedupe(list))
	}
	return g, nil
}

type langText struct {
	Lang string `xml:"lang,attr"`
	Text string `xml:",chardata"`
}

// pick prefers a Chinese text, then English, then the first one.
func pick(list []langText) string {
	if len(list) == 0 {
		return ""
	}
	for _, pref := range []string{"zh", "en"} {
		for _, t := range list {
			if strings.HasPrefix(strings.ToLower(t.Lang), pref) && strings.TrimSpace(t.Text) != "" {
				return t.Text
			}
		}
	}
	return list[0].Text
}

// mergeMidnight joins the two halves of a programme some guides split at
// midnight (23:52-00:00 and 00:00-00:34 with the same title): the second
// half alone would be a few-minute programme starting at 00:00 that misses
// the film's real start. Only same-titled entries touching local midnight
// are joined; back-to-back programmes with the same title during the day
// stay as the guide lists them.
func mergeMidnight(list []Programme) []Programme {
	if len(list) < 2 {
		return list
	}
	out := list[:1]
	for _, p := range list[1:] {
		last := &out[len(out)-1]
		if last.Stop == p.Start && strings.TrimSpace(last.Title) != "" &&
			strings.TrimSpace(last.Title) == strings.TrimSpace(p.Title) && isLocalMidnight(p.Start) && p.Stop > p.Start {
			if p.Stop > last.Stop {
				last.Stop = p.Stop
			}
			if last.Desc == "" {
				last.Desc = p.Desc
			}
			if last.Category == "" {
				last.Category = p.Category
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

func isLocalMidnight(ms int64) bool {
	t := time.UnixMilli(ms).Local()
	h, m, s := t.Clock()
	return h == 0 && m == 0 && s == 0 && t.Nanosecond() == 0
}

func dedupe(list []Programme) []Programme {
	out := list[:0]
	for i, p := range list {
		if i > 0 && p.Start == out[len(out)-1].Start {
			continue
		}
		out = append(out, p)
	}
	return out
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func attr(se xml.StartElement, name string) string {
	for _, a := range se.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// parseXMLTVTime reads "20240115183000 +0800" (the offset may be missing:
// UTC; seconds may be missing).
func parseXMLTVTime(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	digits, tz, _ := strings.Cut(s, " ")
	if len(digits) > 14 && (digits[14] == '+' || digits[14] == '-') {
		tz = digits[14:]
		digits = digits[:14]
	}
	layout := "20060102150405"
	if len(digits) == 12 {
		layout = "200601021504"
	} else if len(digits) != 14 {
		return 0, false
	}
	loc := time.UTC
	tz = strings.TrimSpace(tz)
	if tz != "" && tz != "Z" && tz != "UTC" && tz != "GMT" {
		if t, err := time.Parse("-0700", tz); err == nil {
			_, off := t.Zone()
			loc = time.FixedZone("", off)
		} else if t, err := time.Parse("-07:00", tz); err == nil {
			_, off := t.Zone()
			loc = time.FixedZone("", off)
		}
	}
	t, err := time.ParseInLocation(layout, digits, loc)
	if err != nil {
		return 0, false
	}
	return t.UnixMilli(), true
}

// NowNext finds the programme on at `at` and the one after it.
func NowNext(list []Programme, at int64) (now, next *Programme) {
	i := sort.Search(len(list), func(i int) bool { return list[i].Stop > at })
	if i >= len(list) {
		return nil, nil
	}
	if list[i].Start <= at {
		now = &list[i]
		if i+1 < len(list) {
			next = &list[i+1]
		}
		return now, next
	}
	return nil, &list[i]
}

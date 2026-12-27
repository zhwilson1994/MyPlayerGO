package iptv

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MaxCatchupDays is how many days before today can be replayed (today is
// the sixth day shown).
const MaxCatchupDays = 5

// ReplayDays says how many days before today a channel can play back:
// catchup-days of the playlist (at most MaxCatchupDays), 0 when the
// channel has no catch-up. Channels without catchup-source are taken to be
// Huawei-style PLTV/TVOD unicast addresses whose playseek parameter plays
// a time range (most unicast playlists of this kind carry no catchup tags).
func (c Channel) ReplayDays() int {
	mode := strings.ToLower(strings.TrimSpace(c.Catchup))
	if mode == "none" || mode == "disabled" || mode == "no" {
		return 0
	}
	if strings.TrimSpace(c.CatchupSource) == "" && !isPLTVOrTVOD(c.URL) {
		return 0
	}
	days := c.CatchupDays
	if days <= 0 || days > MaxCatchupDays {
		days = MaxCatchupDays
	}
	return days
}

// ReplaySinceMs is the first moment that can be replayed for days days
// before today: local midnight of that day (so today plus the days before
// it are whole days).
func ReplaySinceMs(days int, nowMs int64) int64 {
	if days <= 0 {
		return nowMs
	}
	t := time.UnixMilli(nowMs)
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location()).AddDate(0, 0, -days).UnixMilli()
}

func isPLTVOrTVOD(raw string) bool {
	l := strings.ToLower(raw)
	return strings.Contains(l, "/pltv/") || strings.Contains(l, "/tvod/")
}

// CatchupURL builds the address that plays the programme [startMs, stopMs).
// An explicit catchup-source is expanded and, when it is only parameters
// ("?playseek=..."), appended to the channel address; otherwise a PLTV/TVOD
// address gets playseek with local times (yyyyMMddHHmmss-yyyyMMddHHmmss).
func (c Channel) CatchupURL(startMs, stopMs int64) (string, bool) {
	if stopMs <= startMs || c.ReplayDays() == 0 {
		return "", false
	}
	tpl := strings.TrimSpace(c.CatchupSource)
	if tpl == "" {
		tpl = "playseek={start}-{end}"
	}
	expanded, ok := expandCatchup(tpl, startMs, stopMs)
	if !ok {
		return "", false
	}
	out := mergeCatchup(c.URL, expanded)
	if out == "" {
		return "", false
	}
	return out, true
}

var (
	reCatchupBrace = regexp.MustCompile(`\$\{\((b|e)\)([^}]+)\}`)
	reCatchupColon = regexp.MustCompile(`\{(utc|utcend|start|end):([^}]+)\}`)
)

// expandCatchup fills the time placeholders of a catchup-source template.
// Format strings use .NET date tokens (yyyyMMddHHmmss) or the short Kodi
// forms (YmdHMS); a |UTC or :utc suffix means UTC instead of local time.
func expandCatchup(tpl string, startMs, stopMs int64) (string, bool) {
	start := time.UnixMilli(startMs)
	stop := time.UnixMilli(stopMs)
	out := tpl
	out = reCatchupBrace.ReplaceAllStringFunc(out, func(m string) string {
		g := reCatchupBrace.FindStringSubmatch(m)
		t := start
		if g[1] == "e" {
			t = stop
		}
		return formatCatchupTime(t, g[2])
	})
	out = reCatchupColon.ReplaceAllStringFunc(out, func(m string) string {
		g := reCatchupColon.FindStringSubmatch(m)
		t := start
		if g[1] == "utcend" || g[1] == "end" {
			t = stop
		}
		utc := g[1] == "utc" || g[1] == "utcend"
		return formatCatchupLayout(t, g[2], utc)
	})
	r := strings.NewReplacer(
		"${timestamp}", strconv.FormatInt(start.Unix(), 10),
		"${end_timestamp}", strconv.FormatInt(stop.Unix(), 10),
		"{end_timestamp}", strconv.FormatInt(stop.Unix(), 10),
		"${start}", start.Format("20060102150405"),
		"${end}", stop.Format("20060102150405"),
		"{start}", start.Format("20060102150405"),
		"{end}", stop.Format("20060102150405"),
		"{utc}", strconv.FormatInt(start.Unix(), 10),
		"{utcend}", strconv.FormatInt(stop.Unix(), 10),
		"{lutc}", strconv.FormatInt(time.Now().Unix(), 10),
		"{timestamp}", strconv.FormatInt(start.Unix(), 10),
		"{duration}", strconv.FormatInt(stopMs/1000-startMs/1000, 10),
		"{Y}", start.Format("2006"),
		"{m}", start.Format("01"),
		"{d}", start.Format("02"),
		"{H}", start.Format("15"),
		"{M}", start.Format("04"),
		"{S}", start.Format("05"),
	)
	out = r.Replace(out)
	if out == tpl {
		return "", false
	}
	return out, true
}

// formatCatchupTime formats a ${(b)...}/${(e)...} value: "timestamp" is
// Unix seconds, anything else a date format (a |UTC or :utc suffix selects
// UTC).
func formatCatchupTime(t time.Time, spec string) string {
	spec = strings.TrimSpace(spec)
	utc := false
	if strings.HasSuffix(strings.ToLower(spec), "|utc") {
		spec, utc = spec[:len(spec)-4], true
	} else if strings.HasSuffix(strings.ToLower(spec), ":utc") {
		spec, utc = spec[:len(spec)-4], true
	}
	if strings.EqualFold(spec, "timestamp") {
		return strconv.FormatInt(t.Unix(), 10)
	}
	return formatCatchupLayout(t, spec, utc)
}

func formatCatchupLayout(t time.Time, spec string, utc bool) string {
	if utc {
		t = t.UTC()
	} else {
		t = t.Local()
	}
	var layout string
	if strings.Contains(spec, "yyyy") || strings.Contains(spec, "yy") || strings.Contains(spec, "MM") ||
		strings.Contains(spec, "dd") || strings.Contains(spec, "HH") || strings.Contains(spec, "mm") || strings.Contains(spec, "ss") {
		layout = strings.NewReplacer("yyyy", "2006", "yy", "06", "MM", "01", "dd", "02", "HH", "15", "mm", "04", "ss", "05").Replace(spec)
	} else {
		var b strings.Builder
		for _, r := range spec {
			switch r {
			case 'Y':
				b.WriteString("2006")
			case 'm':
				b.WriteString("01")
			case 'd':
				b.WriteString("02")
			case 'H':
				b.WriteString("15")
			case 'M':
				b.WriteString("04")
			case 'S':
				b.WriteString("05")
			default:
				b.WriteRune(r)
			}
		}
		layout = b.String()
	}
	return t.Format(layout)
}

// mergeCatchup puts an expanded catchup-source onto the channel address:
// a full address is used as it is, parameters (with or without a leading
// ?/&) are appended, ? becoming & when the channel address already has a
// query string.
func mergeCatchup(base, expanded string) string {
	expanded = strings.TrimSpace(expanded)
	if expanded == "" {
		return ""
	}
	if strings.Contains(expanded, "://") {
		return expanded
	}
	if strings.HasPrefix(expanded, "?") {
		if strings.Contains(base, "?") {
			return base + "&" + expanded[1:]
		}
		return base + expanded
	}
	if strings.HasPrefix(expanded, "&") {
		if strings.Contains(base, "?") {
			return base + expanded
		}
		return base + "?" + expanded[1:]
	}
	if strings.Contains(base, "?") {
		return base + "&" + expanded
	}
	return base + "?" + expanded
}

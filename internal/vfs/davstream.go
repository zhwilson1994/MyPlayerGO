package vfs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/WhiteBr1ck/MyPlayerGO/internal/store"
)

// A WebDAV file is proxied to the player in growing ranges rather than as
// one request to the end of the file. mpv opens a new request for every
// seek and often reads only a few KB of it (a fragmented MP4 without an
// index: one request per fragment header, 57 for a 5-minute YouTube clip).
// Asked for everything to the end, the server sends megabytes before the
// hang-up reaches it, and over HTTP/2 the next request waits behind them:
// on a busy link that measured 344 ms per seek against 35 ms for a bounded
// range (a quiet link: both about one round trip). Each seek still costs
// one round trip: a fragmented MP4 without an index stays slow over a
// distant server, as many round trips as it has fragments.
// After the first steps the read is a sequential one, and the rest is asked
// for at once: AList and OpenList fetch a cloud drive's file over several
// connections per request, and run dry at the end of each one. With ranges
// of 64 MB that cost a fifth of the speed (OpenList's Quark driver, three
// connections, against one request to the end).
var davChunkSteps = []int64{256 << 10, 1 << 20, davRest}

// davRest is the step that takes everything to the end.
const davRest = 1 << 40

// davChunkTries is how many times in a row one range is asked for before
// the response is cut (mpv's curl stream would take a cut as the end of the
// file, so a dropped range is asked for again from where it stopped). A try
// that brought davChunkSteps[0] or more starts the count anew: the last
// range lasts the whole film, and a server may drop it at every long pause.
const davChunkTries = 3

// errWriter remembers a failed write (the player hung up), which no retry
// of the server's range can mend.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(p []byte) (int, error) {
	n, err := e.w.Write(p)
	if err != nil && e.err == nil {
		e.err = err
	}
	return n, err
}

// parseOneRange reads "bytes=S-" or "bytes=S-E" (end -1 = open).
func parseOneRange(hdr string) (start, end int64, ok bool) {
	spec, found := strings.CutPrefix(strings.TrimSpace(hdr), "bytes=")
	if !found || strings.Contains(spec, ",") {
		return 0, 0, false
	}
	a, b, found := strings.Cut(spec, "-")
	if !found || a == "" {
		return 0, 0, false
	}
	s, err := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	if err != nil || s < 0 {
		return 0, 0, false
	}
	if strings.TrimSpace(b) == "" {
		return s, -1, true
	}
	e, err := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	if err != nil || e < s {
		return 0, 0, false
	}
	return s, e, true
}

// parseContentRange reads "bytes a-b/total".
func parseContentRange(v string) (a, b, total int64, ok bool) {
	spec, found := strings.CutPrefix(strings.TrimSpace(v), "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	rng, tot, found := strings.Cut(spec, "/")
	if !found {
		return 0, 0, 0, false
	}
	as, bs, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, 0, false
	}
	var err1, err2, err3 error
	a, err1 = strconv.ParseInt(as, 10, 64)
	b, err2 = strconv.ParseInt(bs, 10, 64)
	total, err3 = strconv.ParseInt(tot, 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || b < a || total <= b {
		return 0, 0, 0, false
	}
	return a, b, total, true
}

// davRangeReq builds one upstream GET for [from, to].
func davRangeReq(ctx context.Context, srv store.MountServer, target string, from, to int64, validator string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	if validator != "" {
		req.Header.Set("If-Range", validator)
	}
	if srv.Username != "" {
		req.SetBasicAuth(srv.Username, srv.Password)
	}
	return req, nil
}

// davServe is what serveDAVChunked did with a request.
type davServe int

const (
	davProxy davServe = iota // not taken (or the server can't do ranges): the caller answers as before
	davDone                  // answered, or the player hung up
	davBusy                  // the server turned the first range away without being ready to: ask again later
)

// A busy answer is one a cloud drive gives when it wants fewer requests at
// once (OpenList/AList pass the drive's own words on as 500, 429 or 503).
func davTransientStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// davRetryFirst and davRetryStep pace asking again while the server is busy.
// Variables so tests need not wait.
var davRetryFirst, davRetryStep = 150 * time.Millisecond, 2*time.Second

// davRetryOpen is how long opening a file keeps asking a busy server before
// the player is shown the error. A range that starts later (a seek, or a
// read going on) is asked for again as long as the player waits: mpv's curl
// stream takes an HTTP error there for the end of the file, stops the film
// and the app counts it as watched.
var davRetryOpen = 20 * time.Second

// davRetryBudget is davRetryOpen for a request from the start of a file, 0
// (as long as the player waits) for one that starts later.
func davRetryBudget(r *http.Request) time.Duration {
	if start, _, ok := parseOneRange(r.Header.Get("Range")); ok && start > 0 {
		return 0
	}
	return davRetryOpen
}

func nextBackoff(d time.Duration) time.Duration {
	if d <= 0 {
		return davRetryFirst
	}
	d *= 2
	if d > davRetryStep {
		d = davRetryStep
	}
	return d
}

func davBackoff(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		d = davRetryFirst
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// davRangeDo asks for one range of a read already going on, asking again
// while the server is busy or the connection fails, until the player hangs
// up. Every answer that isn't a busy one (206, but also 200, 416, 404) is
// returned for the caller to judge.
func davRangeDo(ctx context.Context, srv store.MountServer, target string, from, to int64, validator string) (*http.Response, error) {
	wait := time.Duration(0)
	for {
		req, err := davRangeReq(ctx, srv, target, from, to, validator)
		if err != nil {
			return nil, err
		}
		resp, err := streamClientFor(srv).Do(req)
		if err == nil && !davTransientStatus(resp.StatusCode) {
			return resp, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		} else {
			resp.Body.Close()
		}
		wait = nextBackoff(wait)
		if !davBackoff(ctx, wait) {
			return nil, ctx.Err()
		}
	}
}

// davProxy answers a WebDAV GET (or HEAD) as a plain proxy, Range and
// conditionals forwarded. A busy answer is returned as an error so the
// caller can ask again; every other answer is handed back as it is.
func davPlainProxy(r *http.Request, srv store.MountServer, target string) (*http.Response, error) {
	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		return nil, err
	}
	for _, hk := range []string{"Range", "If-Range", "If-Modified-Since", "If-None-Match"} {
		if v := r.Header.Get(hk); v != "" {
			upReq.Header.Set(hk, v)
		}
	}
	if srv.Username != "" {
		upReq.SetBasicAuth(srv.Username, srv.Password)
	}
	resp, err := streamClientFor(srv).Do(upReq)
	if err != nil {
		return nil, err
	}
	if davTransientStatus(resp.StatusCode) {
		resp.Body.Close()
		return nil, fmt.Errorf("server busy (HTTP %d)", resp.StatusCode)
	}
	return resp, nil
}

// serveDAVChunked answers a GET with one Range by asking the server for
// growing ranges. It returns davProxy, having written nothing, when the
// request or the server's first answer doesn't fit (the caller proxies it
// whole as before), and davBusy when the server turned the first range away
// as busy (the caller asks again later).
func serveDAVChunked(w http.ResponseWriter, r *http.Request, srv store.MountServer, target string) davServe {
	if r.Method != http.MethodGet {
		return davProxy
	}
	start, end, ok := parseOneRange(r.Header.Get("Range"))
	if !ok || (end >= 0 && end-start+1 <= davChunkSteps[0]) {
		return davProxy
	}
	first := start + davChunkSteps[0] - 1
	req, err := davRangeReq(r.Context(), srv, target, start, first, r.Header.Get("If-Range"))
	if err != nil {
		return davProxy
	}
	resp, err := streamClientFor(srv).Do(req)
	if err != nil {
		if r.Context().Err() != nil {
			return davDone
		}
		return davBusy
	}
	if davTransientStatus(resp.StatusCode) {
		resp.Body.Close()
		return davBusy
	}
	a, b, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
	if resp.StatusCode != http.StatusPartialContent || !ok || a != start {
		resp.Body.Close()
		return davProxy
	}
	if end < 0 || end >= total {
		end = total - 1
	}
	// The same file for every later range: a strong ETag, else the date.
	validator := resp.Header.Get("ETag")
	if validator == "" || strings.HasPrefix(validator, "W/") {
		validator = resp.Header.Get("Last-Modified")
	}
	h := w.Header()
	for _, hk := range []string{"Content-Type", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := resp.Header.Get(hk); v != "" {
			h.Set(hk, v)
		}
	}
	h.Set("Accept-Ranges", "bytes")
	h.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	w.WriteHeader(http.StatusPartialContent)

	buf := make([]byte, 256<<10)
	off := start
	out := &errWriter{w: w}
	// copyBody writes the body until want bytes or an error; off advances.
	copyBody := func(body io.Reader, want int64) error {
		n, err := io.CopyBuffer(out, io.LimitReader(body, want), buf)
		off += n
		if err == nil && n < want {
			err = io.ErrUnexpectedEOF
		}
		return err
	}
	firstEnd := min(b, end)
	from := off // where the request at hand began
	cerr := copyBody(resp.Body, firstEnd-start+1)
	resp.Body.Close()
	step := 1
	tries := 0
	for off <= end {
		if out.err != nil || r.Context().Err() != nil {
			return davDone // the player hung up
		}
		if cerr != nil {
			if off-from >= davChunkSteps[0] {
				tries = 0
			}
			if tries++; tries >= davChunkTries {
				return davDone // cut: nothing more to give
			}
			select {
			case <-r.Context().Done():
				return davDone
			case <-time.After(time.Duration(tries) * 300 * time.Millisecond):
			}
		} else {
			tries = 0
		}
		n := davChunkSteps[min(step, len(davChunkSteps)-1)]
		from = off
		to := min(off+n-1, end)
		// A busy server is asked again until it answers or the player hangs
		// up: ending the answer here would read as the end of the film.
		resp, err := davRangeDo(r.Context(), srv, target, off, to, validator)
		if err != nil {
			return davDone
		}
		ra, _, _, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if resp.StatusCode != http.StatusPartialContent || !ok || ra != off {
			// Changed on the server (If-Range gave the whole file) or a
			// server that stopped reading by ranges: end here.
			resp.Body.Close()
			return davDone
		}
		cerr = copyBody(resp.Body, to-off+1)
		resp.Body.Close()
		if cerr == nil {
			step++
		}
	}
	return davDone
}

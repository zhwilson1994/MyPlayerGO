package vfs

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhiteBr1ck/MyPlayerGO/internal/store"
)

// A busy answer (a cloud drive asking for fewer requests at once, passed on
// as 500) on the range a seek asks for is waited out inside the gateway:
// the player gets the range it asked for, not an HTTP error it would take
// for the end of the film.
func TestWebDAVWaitsOutBusyRange(t *testing.T) {
	oldFirst, oldStep := davRetryFirst, davRetryStep
	davRetryFirst, davRetryStep = time.Millisecond, 4*time.Millisecond
	defer func() { davRetryFirst, davRetryStep = oldFirst, oldStep }()

	data := davTestData(2 << 20)
	var busy atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" && r.Header.Get("Range") != "bytes=100-" && busy.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("drive is busy"))
			return
		}
		http.ServeContent(w, r, "f.mp4", time.Unix(1700000000, 0), bytes.NewReader(data))
	}))
	defer ts.Close()

	st := store.NewManager(t.TempDir())
	_ = st.Update(func(s *store.State) { s.Servers = []store.MountServer{serverFor("WebDAV", ts.URL)} })
	gw, err := StartGateway(st)
	if err != nil {
		t.Fatal(err)
	}
	defer gw.Close()

	target := url.QueryEscape(ts.URL + "/f.mp4")
	req, _ := http.NewRequest("GET", gw.BaseURL+"/stream/webdav/s1?target="+target, nil)
	req.Header.Set("Range", "bytes=100-")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := new(bytes.Buffer)
	_, _ = body.ReadFrom(resp.Body)
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(body.Bytes(), data[100:]) {
		t.Fatalf("status %d, %d of %d bytes", resp.StatusCode, body.Len(), len(data)-100)
	}
}

// A busy answer while opening a file still becomes the gateway's error after
// a while, so a server that is really down is reported instead of waiting
// forever.
func TestWebDAVBusyOpenGivesUp(t *testing.T) {
	oldFirst, oldOpen := davRetryFirst, davRetryOpen
	davRetryFirst, davRetryOpen = time.Millisecond, 20*time.Millisecond
	defer func() { davRetryFirst, davRetryOpen = oldFirst, oldOpen }()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	st := store.NewManager(t.TempDir())
	_ = st.Update(func(s *store.State) { s.Servers = []store.MountServer{serverFor("WebDAV", ts.URL)} })
	gw, err := StartGateway(st)
	if err != nil {
		t.Fatal(err)
	}
	defer gw.Close()

	target := url.QueryEscape(ts.URL + "/f.mp4")
	req, _ := http.NewRequest("GET", gw.BaseURL+"/stream/webdav/s1?target="+target, nil)
	req.Header.Set("Range", "bytes=0-")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", resp.StatusCode)
	}
}

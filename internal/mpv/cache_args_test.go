package mpv

import (
	"slices"
	"testing"
)

func TestCacheArgs(t *testing.T) {
	cases := []struct {
		in   int
		want []string
	}{
		{1024, []string{"--demuxer-max-bytes=768MiB", "--demuxer-max-back-bytes=256MiB", "--cache=yes"}},
		{512, []string{"--demuxer-max-bytes=384MiB", "--demuxer-max-back-bytes=128MiB", "--cache=yes"}},
		{2048, []string{"--demuxer-max-bytes=1536MiB", "--demuxer-max-back-bytes=512MiB", "--cache=yes"}},
		{128, []string{"--demuxer-max-bytes=96MiB", "--demuxer-max-back-bytes=32MiB", "--cache=yes"}},
		{0, []string{"--demuxer-max-bytes=48MiB", "--demuxer-max-back-bytes=16MiB", "--cache=yes"}},
	}
	for _, c := range cases {
		if got := cacheArgs(c.in); !slices.Equal(got, c.want) {
			t.Errorf("cacheArgs(%d) = %v, want %v", c.in, got, c.want)
		}
	}
}

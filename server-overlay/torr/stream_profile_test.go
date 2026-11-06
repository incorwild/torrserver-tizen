package torr

import "testing"

func TestStreamingReadAheadUsesLargerCacheWithoutExhaustingIt(t *testing.T) {
	for _, tc := range []struct {
		cache   int64
		percent int
		want    int64
	}{
		{64 << 20, 75, 32 << 20},
		{128 << 20, 95, 96 << 20},
		{4 << 20, 95, 4 << 20},
		{0, 95, 16 << 20},
		{128 << 20, 1000, 96 << 20},
	} {
		if got := streamingReadAhead(tc.cache, tc.percent); got != tc.want {
			t.Fatalf("cache=%d percent=%d: got %d want %d", tc.cache, tc.percent, got, tc.want)
		}
	}
}

package torr

// Reserve container headers/tail and cap speculative downloading to leave room
// for a second range reader. Larger caches must actually request more than the
// old fixed 16 MiB, otherwise increasing the cache cannot absorb network dips.
func streamingReadAhead(capacity int64, percent int) int64 {
	if capacity <= 0 {
		return 16 << 20
	}
	if percent < 5 {
		percent = 5
	}
	if percent > 100 {
		percent = 100
	}
	ahead := capacity*int64(percent)/100 - (16 << 20)
	if ahead < 16<<20 {
		ahead = 16 << 20
	}
	if ahead > 96<<20 {
		ahead = 96 << 20
	}
	if ahead > capacity {
		ahead = capacity
	}
	return ahead
}

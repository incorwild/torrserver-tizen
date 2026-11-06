package torr

import "server/torr/state"

func (t *Torrent) preloadStreamObserver(path string, length int64, offset func() int64) func(int) {
	var consumed int64
	return func(n int) {
		consumed += int64(n)
		if consumed < 1<<20 {
			return
		}
		consumed = 0
		position := offset()
		if position < 8<<20 || position >= length-(8<<20) {
			return
		}
		t.muTorrent.Lock()
		defer t.muTorrent.Unlock()
		if t.Stat == state.TorrentPreload && t.preloadFilePath == path && t.preloadCancel != nil {
			t.preloadCancel()
		}
	}
}

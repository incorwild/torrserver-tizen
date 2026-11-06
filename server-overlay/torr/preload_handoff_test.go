package torr

import (
	"context"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"server/settings"
	"server/torr/state"
	"testing"
	"time"
)

func TestPreloadHandoffRequiresSameFileAndMeaningfulVideo(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		position   int64
		bytes      int
		stat state.TorrentStat
		want       bool
	}{
		{"resume", "movie.mkv", 16 << 20, 1 << 20, state.TorrentPreload, true},
		{"header", "movie.mkv", 1 << 20, 2 << 20, state.TorrentPreload, false},
		{"tail", "movie.mkv", 60 << 20, 2 << 20, state.TorrentPreload, false},
		{"smallprobe", "movie.mkv", 16 << 20, 32768, state.TorrentPreload, false},
		{"differentfile", "other.mkv", 16 << 20, 2 << 20, state.TorrentPreload, false},
		{"notpreloading", "movie.mkv", 16 << 20, 2 << 20, state.TorrentWorking, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			tor := &Torrent{Stat: tc.stat, preloadCancel: cancel, preloadFilePath: "movie.mkv"}
			observe := tor.preloadStreamObserver(tc.path, 64<<20, func() int64 { return tc.position })
			observe(tc.bytes)
			if (ctx.Err() != nil) != tc.want {
				t.Fatal("unexpected handoff")
			}
			if tor.Stat != tc.stat {
				t.Fatal("observer prematurely changed job ownership/state")
			}
		})
	}
}

func TestHTTPResumeCancelsOnlyPreloadAndPreservesRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "movie.mkv")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(64 << 20); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tor := &Torrent{Stat: state.TorrentPreload, preloadCancel: cancel, preloadFilePath: "movie.mkv"}
	stream := newBufferedStreamReader(f, 1<<20)
	stream.onRead = tor.preloadStreamObserver("movie.mkv", 64<<20, func() int64 { p, _ := f.Seek(0, io.SeekCurrent); return p })
	req := httptest.NewRequest(http.MethodGet, "http://tv/movie.mkv", nil)
	req.Header.Set("Range", "bytes=16777216-18874367")
	resp := httptest.NewRecorder()
	resp.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(resp, req, "movie.mkv", time.Unix(1, 0), stream)
	if resp.Code != 206 || resp.Body.Len() != 2<<20 || ctx.Err() == nil {
		t.Fatalf("range or handoff failed: status%d bytes%d ctx%v", resp.Code, resp.Body.Len(), ctx.Err())
	}
}

func TestPreloadHandoffUnblocksUnavailableTorrentData(t *testing.T) {
	initTestGlobals(t)
	settings.BTsets.TorrentDisconnectTimeout = 30
	bt := NewBTS()
	InitApiHelper(bt)
	if err := bt.Connect(); err != nil {
		t.Fatal(err)
	}
	defer bt.Disconnect()
	info := metainfo.Info{Name: "movie.mkv", Length: 64 << 20, PieceLength: 1 << 20, Pieces: make([]byte, 64*20)}
	mi := metainfo.MetaInfo{InfoBytes: bencode.MustMarshal(info)}
	tor, err := NewTorrent(&torrent.TorrentSpec{InfoBytes: mi.InfoBytes, InfoHash: mi.HashInfoBytes(), DisplayName: info.Name}, bt)
	if err != nil {
		t.Fatal(err)
	}
	if !tor.GotInfo() {
		t.Fatal("metadata")
	}
	done := make(chan struct{})
	go func() { tor.Preload(1, 32<<20); close(done) }()
	deadline := time.Now().Add(time.Second)
	for {
		tor.muTorrent.Lock()
		ready := tor.preloadCancel != nil && tor.preloadFilePath == "movie.mkv"
		tor.muTorrent.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("preload did not start")
		}
		time.Sleep(time.Millisecond)
	}
	observe := tor.preloadStreamObserver("movie.mkv", 64<<20, func() int64 { return 16 << 20 })
	observe(1 << 20)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelled preload stayed blocked")
	}
	tor.muTorrent.Lock()
	defer tor.muTorrent.Unlock()
	if tor.Stat != state.TorrentWorking || tor.preloadCancel != nil {
		t.Fatal("job did not release state")
	}
}

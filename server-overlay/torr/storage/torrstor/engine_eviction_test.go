package torrstor

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"io"
	"testing"
)

func TestEngineCacheRepeatedEvictionAndSeekIntegrity(t *testing.T) {
	initTestSettings(t)
	data := make([]byte, 64<<10)
	for i := range data {
		data[i] = byte(i*31 + i/97)
	}
	h := sha1.Sum(data)
	raw, err := bencode.Marshal(metainfo.Info{Name: "cache.bin", Length: int64(len(data)), PieceLength: int64(len(data)), Pieces: h[:]})
	if err != nil {
		t.Fatal(err)
	}
	stor := NewStorage(1 << 20)
	cfg := torrent.NewDefaultClientConfig()
	cfg.DefaultStorage = stor
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisableIPv6 = true
	cfg.DisableUTP = true
	cfg.ListenPort = 0
	client, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	tor, err := client.AddTorrent(&metainfo.MetaInfo{InfoBytes: raw})
	if err != nil {
		t.Fatal(err)
	}
	cache := stor.GetCache(tor.InfoHash())
	cache.SetTorrent(tor)
	p := cache.getPieces()[0]
	r := tor.NewReader()
	defer r.Close()
	r.SetResponsive()
	for round := 0; round < 20; round++ {
		if _, err = p.WriteAt(data, 0); err != nil {
			t.Fatal(err)
		}
		p.MarkComplete()
		tor.Piece(0).UpdateCompletion()
		r.Seek(0, io.SeekStart)
		got, err := io.ReadAll(r)
		if err != nil || sha256.Sum256(got) != sha256.Sum256(data) {
			t.Fatalf("round%d corrupted read: %v", round, err)
		}
		if !p.Release() {
			t.Fatalf("round%d idle eviction failed", round)
		}
		if p.Size != 0 || p.Complete || len(p.mPiece.blocks) != 0 || tor.PieceState(0).Complete {
			t.Fatalf("round%d retained stale state", round)
		}
	}
	// A range crossing the final storage block still returns the identical tail.
	p.WriteAt(data, 0)
	p.MarkComplete()
	tor.Piece(0).UpdateCompletion()
	r.Seek(-32771, io.SeekEnd)
	tail, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(tail, data[len(data)-32771:]) {
		t.Fatal("tail seek integrity", err)
	}
}

package torrent

import (
	"bytes"
	"context"
	"crypto/sha1"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"io"
	"sync"
	"testing"
	"time"
)

type evictionStore struct {
	mu           sync.RWMutex
	data         []byte
	complete     bool
	readStarted  chan struct{}
	continueRead chan struct{}
	readOnce     sync.Once
}

func (s *evictionStore) OpenTorrent(*metainfo.Info, metainfo.Hash) (storage.TorrentImpl, error) {
	return s, nil
}
func (s *evictionStore) Close() error                           { return nil }
func (s *evictionStore) Piece(metainfo.Piece) storage.PieceImpl { return s }
func (s *evictionStore) WriteAt(b []byte, o int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = make([]byte, 64<<10)
	}
	return copy(s.data[o:], b), nil
}
func (s *evictionStore) ReadAt(b []byte, o int64) (int, error) {
	if s.readStarted != nil {
		s.readOnce.Do(func() { close(s.readStarted); <-s.continueRead })
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data == nil {
		return 0, io.EOF
	}
	return copy(b, s.data[o:]), nil
}
func (s *evictionStore) MarkComplete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.complete = true
	return nil
}
func (s *evictionStore) MarkNotComplete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.complete = false
	return nil
}
func (s *evictionStore) Completion() storage.Completion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return storage.Completion{Complete: s.complete, Ok: true}
}
func (s *evictionStore) release() { s.mu.Lock(); defer s.mu.Unlock(); s.data = nil; s.complete = false }

func evictionFixture(t *testing.T) (*Client, *Torrent, *evictionStore) {
	t.Helper()
	s := &evictionStore{}
	cfg := NewDefaultClientConfig()
	cfg.DefaultStorage = s
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisableIPv6 = true
	cfg.DisableUTP = true
	cfg.ListenPort = 0
	c, e := NewClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	data := bytes.Repeat([]byte{0x53}, 64<<10)
	h := sha1.Sum(data)
	info := metainfo.Info{Name: "eviction.bin", Length: int64(len(data)), PieceLength: int64(len(data)), Pieces: h[:]}
	raw, e := bencode.Marshal(info)
	if e != nil {
		t.Fatal(e)
	}
	tor, e := c.AddTorrent(&metainfo.MetaInfo{InfoBytes: raw})
	if e != nil {
		t.Fatal(e)
	}
	return c, tor, s
}

// Reproduces external eviction followed by a new out-of-order write. Stale
// dirtyChunks must not let a responsive reader consume zero-filled lost data.
func TestResponsiveReaderDoesNotReadEvictedPartialData(t *testing.T) {
	c, tor, s := evictionFixture(t)
	p := &tor.pieces[0]
	first := bytes.Repeat([]byte{0x53}, 16<<10)
	s.WriteAt(first, 0)
	c.lock()
	p.dirtyChunks.Add(0)
	c.unlock()
	r := tor.NewReader()
	defer r.Close()
	r.SetResponsive()
	got := make([]byte, 32)
	if _, e := io.ReadFull(r, got); e != nil || !bytes.Equal(got, first[:32]) {
		t.Fatal("initial read", e)
	}
	if !p.TryEvictStorage(s.release) {
		t.Fatal("idle partial piece was not evicted")
	}
	s.WriteAt(bytes.Repeat([]byte{0x53}, 16<<10), 16<<10)
	c.lock()
	p.dirtyChunks.Add(1)
	c.unlock()
	r.Seek(0, io.SeekStart)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	n, e := r.ReadContext(ctx, got)
	if n != 0 || e == nil {
		t.Fatalf("read evicted block: n=%d err=%v data=%x", n, e, got)
	}
	s.WriteAt(first, 0)
	c.lock()
	p.dirtyChunks.Add(0)
	c.event.Broadcast()
	c.unlock()
	if n, e = r.Read(got); e != nil || n != len(got) || !bytes.Equal(got, first[:len(got)]) {
		t.Fatalf("refetch failed: %d %v %x", n, e, got)
	}
}

func TestEvictionSkipsPendingWriterAndHash(t *testing.T) {
	c, tor, s := evictionFixture(t)
	p := &tor.pieces[0]
	p.incrementPendingWrites()
	if p.TryEvictStorage(func() { t.Error("released during write") }) {
		t.Fatal("evicted pending write")
	}
	p.decrementPendingWrites()
	c.lock()
	p.hashing = true
	c.unlock()
	if p.TryEvictStorage(func() { t.Error("released during hash") }) {
		t.Fatal("evicted hashing piece")
	}
	c.lock()
	p.hashing = false
	c.unlock()
	if !p.TryEvictStorage(s.release) {
		t.Fatal("idle eviction did not recover")
	}
}

func TestEvictionCannotRaceResponsiveRead(t *testing.T) {
	c, tor, s := evictionFixture(t)
	p := &tor.pieces[0]
	data := bytes.Repeat([]byte{0x53}, 16<<10)
	s.WriteAt(data, 0)
	c.lock()
	p.dirtyChunks.Add(0)
	c.unlock()
	s.readStarted = make(chan struct{})
	s.continueRead = make(chan struct{})
	r := tor.NewReader()
	defer r.Close()
	r.SetResponsive()
	done := make(chan error, 1)
	go func() {
		b := make([]byte, 32)
		_, err := io.ReadFull(r, b)
		if err == nil && !bytes.Equal(b, data[:32]) {
			err = io.ErrUnexpectedEOF
		}
		done <- err
	}()
	select {
	case <-s.readStarted:
	case <-time.After(time.Second):
		t.Fatal("read did not start")
	}
	if p.TryEvictStorage(func() { t.Error("storage released while reader held a lease") }) {
		t.Error("active read evicted")
	}
	close(s.continueRead)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("read deadlocked")
	}
	if !p.TryEvictStorage(s.release) {
		t.Fatal("reader leaked eviction lease")
	}
}

package torrstor

import (
	"bytes"
	"crypto/sha256"
	"math/rand"
	"testing"
)

func TestMemPieceShuffledBlocksPreserveFullPiece(t *testing.T) {
	c := &Cache{pieceLength: 8 << 20}
	c.isClosed.Store(true)
	m := NewMemPiece(&Piece{cache: c})
	data := make([]byte, c.pieceLength)
	rng := rand.New(rand.NewSource(42))
	rng.Read(data)
	for _, block := range rng.Perm(len(data) / int(memBlockSize)) {
		start := block * int(memBlockSize)
		if _, err := m.WriteAt(data[start:start+int(memBlockSize)], int64(start)); err != nil {
			t.Fatal(err)
		}
	}
	out := make([]byte, len(data))
	// Read across unaligned block boundaries as the HTTP player does.
	for start := 0; start < len(out); {
		end := start + 32771
		if end > len(out) {
			end = len(out)
		}
		n, err := m.ReadAt(out[start:end], int64(start))
		if err != nil || n != end-start {
			t.Fatalf("read %d: %d %v", start, n, err)
		}
		start = end
	}
	if sha256.Sum256(out) != sha256.Sum256(data) {
		t.Fatal("piece hash changed")
	}
}

func TestMemPieceSparseOutOfOrderAndRelease(t *testing.T) {
	c := &Cache{pieceLength: 8 << 20}
	c.isClosed.Store(true) // do not run cache cleanup in this isolated test
	p := &Piece{cache: c}
	m := NewMemPiece(p)
	data := bytes.Repeat([]byte{0x57}, 32<<10)
	if n, err := m.WriteAt(data, (4<<20)+3); err != nil || n != len(data) {
		t.Fatalf("write: %d, %v", n, err)
	}
	if len(m.blocks) != 3 {
		t.Fatalf("allocated %d blocks, want 3", len(m.blocks))
	}
	got := make([]byte, len(data)+2)
	if n, err := m.ReadAt(got, (4<<20)+2); err != nil || n != len(got) {
		t.Fatalf("read: %d, %v", n, err)
	}
	if got[0] != 0 || got[len(got)-1] != 0 || !bytes.Equal(got[1:len(got)-1], data) {
		t.Fatal("read did not preserve data and unwritten zero bytes")
	}
	m.Release()
	if len(m.blocks) != 0 || p.Size != 0 {
		t.Fatal("release retained data")
	}
}

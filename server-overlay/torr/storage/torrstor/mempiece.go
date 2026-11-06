package torrstor

import (
	"io"
	"sync"
	"time"
)

type MemPiece struct {
	piece *Piece

	blocks map[int64][]byte
	mu     sync.RWMutex
}

// Allocate only received torrent blocks: large pieces can otherwise reserve
// many megabytes for a single small, out-of-order write.
const memBlockSize int64 = 16 << 10

func NewMemPiece(p *Piece) *MemPiece {
	return &MemPiece{piece: p}
}

func (p *MemPiece) WriteAt(b []byte, off int64) (n int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if off < 0 || off >= p.piece.cache.pieceLength {
		return 0, io.ErrShortWrite
	}
	if p.blocks == nil {
		go p.piece.cache.cleanPieces()
		p.blocks = make(map[int64][]byte)
	}
	for n < len(b) && off < p.piece.cache.pieceLength {
		index, inner := off/memBlockSize, off%memBlockSize
		block := p.blocks[index]
		if block == nil {
			blockLen := memBlockSize
			if remaining := p.piece.cache.pieceLength - index*memBlockSize; remaining < blockLen {
				blockLen = remaining
			}
			block = make([]byte, blockLen)
			p.blocks[index] = block
		}
		written := copy(block[inner:], b[n:])
		n += written
		off += int64(written)
	}
	p.piece.Size += int64(n)
	if p.piece.Size > p.piece.cache.pieceLength {
		p.piece.Size = p.piece.cache.pieceLength
	}
	p.piece.Accessed = time.Now().Unix()
	if n < len(b) {
		err = io.ErrShortWrite
	}
	return
}

func (p *MemPiece) ReadAt(b []byte, off int64) (n int, err error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if off < 0 || off >= p.piece.cache.pieceLength || p.blocks == nil {
		return 0, io.EOF
	}
	start := off
	for n < len(b) && off < p.piece.cache.pieceLength {
		index, inner := off/memBlockSize, off%memBlockSize
		count := int(memBlockSize - inner)
		if count > len(b)-n {
			count = len(b) - n
		}
		if int64(count) > p.piece.cache.pieceLength-off {
			count = int(p.piece.cache.pieceLength - off)
		}
		if block := p.blocks[index]; block != nil {
			copy(b[n:n+count], block[inner:inner+int64(count)])
		} else {
			clear(b[n : n+count])
		}
		n += count
		off += int64(count)
	}
	p.piece.Accessed = time.Now().Unix()
	if int64(len(b))+start >= p.piece.Size {
		go p.piece.cache.cleanPieces()
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (p *MemPiece) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.blocks = nil
	p.piece.Size = 0
	p.piece.Complete = false
}

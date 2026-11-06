package torrent

// TryEvictStorage atomically invalidates downloaded-block bookkeeping and frees
// the matching storage bytes. release must only touch storage, not call back
// into the torrent client. Busy pieces are skipped instead of waiting under
// the client lock (pending writers need that lock to finish).
func (p *Piece) TryEvictStorage(release func()) bool {
	cl := p.t.cl
	cl.lock()
	defer cl.unlock()
	if p.t.closed.IsSet() || p.t.storage == nil || p.activeStorageReads != 0 || p.hashing || p.t.pieceQueuedForHash(p.index) {
		return false
	}
	p.pendingWritesMutex.Lock()
	busy := p.pendingWrites != 0
	p.pendingWritesMutex.Unlock()
	if busy {
		return false
	}
	for cn := range p.t.conns {
		for req := range cn.requests {
			if int(req.Index) == int(p.index) {
				cn.postCancel(req)
			}
		}
	}
	release()
	p.priority = PiecePriorityNone
	p.dirtyChunks.Clear()
	p.t.reapPieceTouchers(p.index)
	p.t.updatePieceCompletion(p.index)
	p.t.updatePiecePriority(p.index)
	p.t.tickleReaders()
	return true
}

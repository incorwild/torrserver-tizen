package torrent

import (
	"fmt"
	"time"
)

func peerDuplicateTimeout(value time.Duration) time.Duration {
	if value <= 0 {
		return time.Second
	}
	return value
}

// SetEstablishedConnectionLimit preserves existing peers when raising the
// limit; when lowering, the existing worst-peer pruning policy is retained.
func (cl *Client) SetEstablishedConnectionLimit(maximum int) error {
	if maximum < 10 || maximum > 150 {
		return fmt.Errorf("connection limit must be 10..150")
	}
	cl.lock()
	defer cl.unlock()
	cl.config.EstablishedConnsPerTorrent = maximum
	for _, t := range cl.torrents {
		t.setMaxEstablishedConnsLocked(maximum)
	}
	return nil
}

// SetPeerRequestPolicy changes only future download scheduling. It neither
// closes connections nor cancels in-flight requests. Old timers drain normally.
func (cl *Client) SetPeerRequestPolicy(minimum int, duplicate time.Duration) error {
	if minimum < 2 || minimum > 64 || duplicate < 250*time.Millisecond || duplicate > 10*time.Second {
		return fmt.Errorf("peer policy requires queue 2..64 and timeout 250..10000ms")
	}
	cl.lock()
	defer cl.unlock()
	cl.config.MinPeerRequests = minimum
	cl.config.DuplicateRequestTimeout = duplicate
	for _, t := range cl.torrents {
		t.duplicateRequestTimeout = duplicate
		for cn := range t.conns {
			cn.updateRequests()
		}
	}
	return nil
}

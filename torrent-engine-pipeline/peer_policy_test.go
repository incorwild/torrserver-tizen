package torrent

import (
	pp "github.com/anacrolix/torrent/peer_protocol"
	"testing"
	"time"
)

func TestLivePeerPolicyPreservesConnectionsAndPendingRequests(t *testing.T) {
	cn := chokeFixture(2)
	defer stopChokeFixture(cn)
	cl := cn.t.cl
	cl.torrents = map[InfoHash]*Torrent{{}: cn.t}
	cn.PeerChoked = false
	cn.fillWriteBuffer(func(pp.Message) bool { return true })
	before := len(cn.requests)
	if err := cl.SetPeerRequestPolicy(32, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if len(cn.requests) != before || len(cn.t.conns) != 1 {
		t.Fatal("policy disrupted requests or connections")
	}
	if cn.t.duplicateRequestTimeout != 3*time.Second || cn.nominalMaxRequests() != 32 {
		t.Fatal("new policy missing")
	}
	if err := cl.SetPeerRequestPolicy(16, time.Second); err != nil {
		t.Fatal(err)
	}
	if cn.t.duplicateRequestTimeout != time.Second || cl.config.MinPeerRequests != 16 {
		t.Fatal("rollback failed")
	}
}

func TestInvalidPeerPolicyDoesNotMutateClient(t *testing.T) {
	cl := &Client{config: &ClientConfig{MinPeerRequests: 16}}
	for _, tc := range []struct {
		q int
		d time.Duration
	}{{0, time.Second}, {65, time.Second}, {16, 0}, {16, 11 * time.Second}} {
		if cl.SetPeerRequestPolicy(tc.q, tc.d) == nil {
			t.Fatal("accepted invalid policy")
		}
		if cl.config.MinPeerRequests != 16 || cl.config.DuplicateRequestTimeout != 0 {
			t.Fatal("invalid policy mutated settings")
		}
	}
}

func TestLegacyDuplicateTimeout(t *testing.T) {
	if peerDuplicateTimeout(0) != time.Second || peerDuplicateTimeout(3*time.Second) != 3*time.Second {
		t.Fatal("timeout default changed")
	}
}

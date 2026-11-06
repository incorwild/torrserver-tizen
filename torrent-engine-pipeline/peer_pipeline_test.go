package torrent

import (
	pp "github.com/anacrolix/torrent/peer_protocol"
	"testing"
)

func TestPeerPipelineFillRespectsRemoteCapacity(t *testing.T) {
	for _, tc := range []struct{ floor, remote, want int }{
		{0, 128, 2}, {16, 128, 16}, {16, 4, 4}, {16, 1, 1}, {1000, 128, 64}, {-5, 128, 2},
	} {
		cn := chokeFixture(2)
		cn.t.cl.config.MinPeerRequests = tc.floor
		cn.PeerMaxRequests = tc.remote
		cn.PeerChoked = false
		cn.fillWriteBuffer(func(pp.Message) bool { return true })
		if got := len(cn.requests); got != tc.want {
			t.Fatalf("floor=%d remote=%d: queued %d want %d", tc.floor, tc.remote, got, tc.want)
		}
		stopChokeFixture(cn)
	}
}

func TestLargerPeerPipelineDoesNotBypassChoke(t *testing.T) {
	cn := chokeFixture(2)
	defer stopChokeFixture(cn)
	cn.t.cl.config.MinPeerRequests = 16
	cn.fillWriteBuffer(func(pp.Message) bool { return true })
	if len(cn.requests) != 0 {
		t.Fatal("requested data from a choked peer")
	}
}

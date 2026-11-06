package torrent

import (
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"testing"
)

func TestLiveConnectionLimitExistingAndFutureTorrents(t *testing.T) {
	c, tor, _ := evictionFixture(t)
	before := tor.storage
	if err := c.SetEstablishedConnectionLimit(80); err != nil {
		t.Fatal(err)
	}
	if tor.maxEstablishedConns != 80 || c.config.EstablishedConnsPerTorrent != 80 || tor.closed.IsSet() || tor.storage != before {
		t.Fatal("live change disrupted torrent or did not update limit")
	}
	info := *tor.info
	info.Name = "second.bin"
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.AddTorrent(&metainfo.MetaInfo{InfoBytes: raw})
	if err != nil {
		t.Fatal(err)
	}
	if second.maxEstablishedConns != 80 {
		t.Fatal("future torrent did not inherit limit")
	}
	if err := c.SetEstablishedConnectionLimit(50); err != nil {
		t.Fatal(err)
	}
	if tor.maxEstablishedConns != 50 || second.maxEstablishedConns != 50 {
		t.Fatal("rollback did not update both torrents")
	}
	for _, invalid := range []int{0, 9, 151} {
		if c.SetEstablishedConnectionLimit(invalid) == nil || c.config.EstablishedConnsPerTorrent != 50 {
			t.Fatal("invalid limit accepted or mutated settings")
		}
	}
}

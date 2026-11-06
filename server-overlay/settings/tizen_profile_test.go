package settings

import "testing"

func TestTizenProfileMigrationPreservesUserConfiguration(t *testing.T) {
	s := &BTSets{CacheSize: 64 << 20, ReaderReadAHead: 75, PreloadCache: 50, ConnectionsLimit: 50,
		ForceEncrypt: true, DisableDHT: true, FriendlyName: "My TV"}
	if !applyTizenStreamingProfile(s) || s.CacheSize != 128<<20 || s.PreloadCache != 75 || s.UseDisk {
		t.Fatal("streaming migration not applied")
	}
	if !s.ForceEncrypt || !s.DisableDHT || s.FriendlyName != "My TV" || s.ConnectionsLimit != 50 {
		t.Fatal("migration changed unrelated settings")
	}
	s.CacheSize = 96 << 20
	if applyTizenStreamingProfile(s) || s.CacheSize != 96<<20 {
		t.Fatal("restart overwrote later user adjustment")
	}
}

func TestPeerPipelineUpgradePreservesExistingCacheAndLimits(t *testing.T) {
	s := &BTSets{TizenBufferVersion: 1, CacheSize: 96 << 20, ReaderReadAHead: 90, PreloadCache: 60, ConnectionsLimit: 50}
	if !applyTizenStreamingProfile(s) || s.PeerRequestQueue != 16 || s.TizenBufferVersion != 2 {
		t.Fatal("pipeline migration missing")
	}
	if s.CacheSize != 96<<20 || s.ReaderReadAHead != 90 || s.PreloadCache != 60 || s.ConnectionsLimit != 50 {
		t.Fatal("pipeline migration overwrote tuning")
	}
	s.PeerRequestQueue = 2
	if applyTizenStreamingProfile(s) || s.PeerRequestQueue != 2 {
		t.Fatal("overwrote queue rollback")
	}
}

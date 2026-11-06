package settings

// Enabled only by the TV shared-library entry point, before settings are loaded.
var TizenStreaming bool

// Migrate once so later user adjustments survive a service restart.
func applyTizenStreamingProfile(s *BTSets) bool {
	if s == nil || s.TizenBufferVersion >= 2 {
		return false
	}
	if s.TizenBufferVersion >= 1 {
		s.PeerRequestQueue = 16
		s.TizenBufferVersion = 2
		return true
	}
	s.CacheSize = 128 << 20
	s.ReaderReadAHead = 95
	s.PreloadCache = 75
	s.UseDisk = false
	s.RemoveCacheOnDrop = true
	s.PeerRequestQueue = 16
	s.TizenBufferVersion = 2
	return true
}

package torr

import (
	"errors"
	"server/settings"
	"time"
)

func TunePeerRequests(queue, timeoutMS int) error {
	if settings.ReadOnly {
		return errors.New("read-only settings")
	}
	if bts == nil {
		return errors.New("torrent client not initialized")
	}
	bts.mu.RLock()
	defer bts.mu.RUnlock()
	if bts.client == nil {
		return errors.New("torrent client unavailable")
	}
	if err := bts.client.SetPeerRequestPolicy(queue, time.Duration(timeoutMS)*time.Millisecond); err != nil {
		return err
	}
	s := *settings.BTsets
	s.PeerRequestQueue = queue
	s.PeerDuplicateTimeoutMS = timeoutMS
	settings.SetBTSets(&s)
	return nil
}

func TuneConnections(limit int) error {
	if settings.ReadOnly {
		return errors.New("read-only settings")
	}
	if bts == nil {
		return errors.New("torrent client not initialized")
	}
	bts.mu.RLock()
	defer bts.mu.RUnlock()
	if bts.client == nil {
		return errors.New("torrent client unavailable")
	}
	if err := bts.client.SetEstablishedConnectionLimit(limit); err != nil {
		return err
	}
	s := *settings.BTsets
	s.ConnectionsLimit = limit
	settings.SetBTSets(&s)
	return nil
}

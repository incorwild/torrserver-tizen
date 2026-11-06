package utils

import (
	"runtime/debug"
	"sync"
	"time"
)

func FreeOSMem() {
	debug.FreeOSMemory()
}

func FreeOSMemGC() {
	// Eviction can happen several times per second during playback. FreeOSMemory
	// already runs a GC; doing two collections for every piece stalls useful I/O.
	if !reclaimMu.TryLock() {
		return
	}
	defer reclaimMu.Unlock()
	if time.Since(lastReclaim) < 10*time.Second {
		return
	}
	lastReclaim = time.Now()
	debug.FreeOSMemory()
}

var reclaimMu sync.Mutex
var lastReclaim time.Time

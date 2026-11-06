// Package main provides a C ABI for an in-process Tizen .NET host.
// Based on upstream server/mobile/torrserverkit; no fork or exec is used.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"server"
	"server/log"
	"server/settings"
	"sync"
	"unsafe"
)

var gate sync.Mutex
var started bool

//export ts_probe
func ts_probe(value C.int) C.int { return value + 7 }

//export ts_start
func ts_start(directory *C.char) (answer *C.char) {
	gate.Lock()
	defer gate.Unlock()
	defer func() {
		if problem := recover(); problem != nil {
			answer = C.CString(fmt.Sprint("startup panic: ", problem))
		}
	}()
	if started {
		return nil
	}
	data := C.GoString(directory)
	if data == "" {
		return C.CString("missing private data directory")
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		return C.CString(err.Error())
	}
	debug.SetMemoryLimit(224 * 1024 * 1024) // soft Go heap target, not total process RSS
	settings.TizenStreaming = true
	settings.Embedded = true
	settings.Path = data
	log.Init(filepath.Join(data, "engine.log"), "")
	settings.Args = &settings.ExecArgs{Port: "8090", Path: data, SearchWA: true}
	if err := server.Start(); err != nil {
		return C.CString(err.Error())
	}
	started = true
	go func() {
		server.WaitServer()
		gate.Lock()
		started = false
		gate.Unlock()
	}()
	return nil
}

//export ts_stop
func ts_stop() {
	gate.Lock()
	defer gate.Unlock()
	if started {
		server.Stop()
		started = false
	}
}

//export ts_free
func ts_free(value *C.char) { C.free(unsafe.Pointer(value)) }

func main() {}

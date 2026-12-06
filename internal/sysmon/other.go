//go:build !linux

package sysmon

import (
	"os"
	"runtime"
	"time"
)

func collect(prev Snapshot) Snapshot {
	host, _ := os.Hostname()
	return Snapshot{
		Available: false,
		At:        time.Now(),
		Hostname:  host,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

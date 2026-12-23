//go:build !windows

package device

import "time"

func ProcessUptime() time.Duration {
	return time.Since(processStarted)
}

var processStarted = time.Now()

// Package harness shares the benchmark window timing loop.
package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"time"

	goview "github.com/chuccp/go-view"
)

// Result is the JSON frame-timing summary printed by a benchmark.
type Result struct {
	Frames           int     `json:"frames"`
	WallUS           int64   `json:"wallUs"`
	P50US            int64   `json:"p50Us"`
	P95US            int64   `json:"p95Us"`
	P99US            int64   `json:"p99Us"`
	MaxUS            int64   `json:"maxUs"`
	JankFrames       int     `json:"jankFrames"`
	FullRedrawFrames int     `json:"fullRedrawFrames"`
	AvgDamageRatio   float64 `json:"avgDamageRatio"`
	AvgLayoutUS      float64 `json:"avgLayoutUs"`
	AvgRecordUS      float64 `json:"avgRecordUs"`
	AvgRecordedNodes float64 `json:"avgRecordedNodes"`
	AvgReusedNodes   float64 `json:"avgReusedNodes"`
	AllocBytes       uint64  `json:"allocBytes"`
	AllocPerFrame    float64 `json:"allocBytesPerFrame"`
}

// Runner drives the warmup, measurement and profiling phases of a benchmark
// window.
type Runner struct {
	started    bool
	warmup     int
	measure    int
	seen       int
	last       time.Time
	first      time.Time
	intervals  []time.Duration
	telemetry  []goview.FrameTelemetry
	allocsBase uint64
	profile    *os.File
}

// EnvInt reads an integer environment variable or returns fallback.
func EnvInt(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return fallback
	}
	return value
}

// AutoStart reports whether benchmarks should start without requiring an
// interactive window activation. This is useful in automated desktop sessions.
func AutoStart() bool {
	enabled := os.Getenv("BENCH_AUTOSTART") == "1"
	if enabled && os.Getenv("BENCH_TRACE") == "1" {
		fmt.Fprintln(os.Stderr, "benchmark: autostart requested")
	}
	return enabled
}

// Begin starts the first measurement step after a short settle delay.
func (r *Runner) Begin(start func()) {
	if r.started {
		return
	}
	r.started = true
	r.warmup = EnvInt("BENCH_WARMUP", 120)
	r.measure = EnvInt("BENCH_FRAMES", 600)
	if os.Getenv("BENCH_TRACE") == "1" {
		fmt.Fprintf(os.Stderr, "benchmark: begin warmup=%d measure=%d\n", r.warmup, r.measure)
	}
	if path := os.Getenv("BENCH_PROFILE"); path != "" {
		if file, err := os.Create(path); err == nil {
			r.profile = file
			_ = pprof.StartCPUProfile(file)
		}
	}
	time.AfterFunc(500*time.Millisecond, func() {
		if os.Getenv("BENCH_TRACE") == "1" {
			fmt.Fprintln(os.Stderr, "benchmark: start queued frame")
		}
		start()
	})
}

// Record accounts for one completed frame and reports whether measurement
// should continue.
func (r *Runner) Record(now time.Time, telemetry ...goview.FrameTelemetry) bool {
	r.seen++
	if r.seen == r.warmup {
		fmt.Println("start")
		r.first = now
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		r.allocsBase = stats.TotalAlloc
	}
	if r.seen > r.warmup && r.seen <= r.warmup+r.measure {
		r.intervals = append(r.intervals, now.Sub(r.last))
		if len(telemetry) > 0 {
			r.telemetry = append(r.telemetry, telemetry[0])
		}
	}
	r.last = now
	return r.seen <= r.warmup+r.measure
}

// Finish stops profiling, prints the summary and closes the window.
func (r *Runner) Finish(end time.Time, finish func()) {
	if r.profile != nil {
		pprof.StopCPUProfile()
		_ = r.profile.Close()
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	allocBytes := memory.TotalAlloc - r.allocsBase
	allocPerFrame := float64(0)
	if len(r.intervals) > 0 {
		allocPerFrame = float64(allocBytes) / float64(len(r.intervals))
	}
	slices.Sort(r.intervals)
	var jankFrames, fullRedrawFrames int
	var damageRatio, layoutUS, recordUS, recordedNodes, reusedNodes float64
	if len(r.telemetry) > 0 {
		for _, telemetry := range r.telemetry {
			if telemetry.Jank {
				jankFrames++
			}
			if telemetry.FullRedraw {
				fullRedrawFrames++
			}
			damageRatio += float64(telemetry.DamageRatio)
			layoutUS += float64(telemetry.Layout.Microseconds())
			recordUS += float64(telemetry.Record.Microseconds())
			recordedNodes += float64(telemetry.RecordedNodes)
			reusedNodes += float64(telemetry.ReusedNodes)
		}
		count := float64(len(r.telemetry))
		damageRatio /= count
		layoutUS /= count
		recordUS /= count
		recordedNodes /= count
		reusedNodes /= count
	}
	data, _ := json.Marshal(Result{
		Frames:           len(r.intervals),
		WallUS:           end.Sub(r.first).Microseconds(),
		P50US:            r.intervals[len(r.intervals)/2].Microseconds(),
		P95US:            r.intervals[len(r.intervals)*95/100].Microseconds(),
		P99US:            r.intervals[len(r.intervals)*99/100].Microseconds(),
		MaxUS:            r.intervals[len(r.intervals)-1].Microseconds(),
		JankFrames:       jankFrames,
		FullRedrawFrames: fullRedrawFrames,
		AvgDamageRatio:   damageRatio,
		AvgLayoutUS:      layoutUS,
		AvgRecordUS:      recordUS,
		AvgRecordedNodes: recordedNodes,
		AvgReusedNodes:   reusedNodes,
		AllocBytes:       allocBytes,
		AllocPerFrame:    allocPerFrame,
	})
	fmt.Printf("done %s\n", data)
	time.AfterFunc(100*time.Millisecond, finish)
}

package main

import (
	"math"
	"runtime"
	"strconv"
	"strings"
)

// Linux PSI reports the share of time at least one task was waiting.
// Missing metrics stay nil so the UI distinguishes unavailable from zero.
type performance struct {
	Load       *[3]float64 `json:"load"`
	CPU        *float64    `json:"cpu"`
	Memory     *float64    `json:"memory"`
	IO         *float64    `json:"io"`
	Goroutines int         `json:"goroutines"`
}

func pressure(path string) *float64 {
	for _, line := range lines(path) {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, f := range fields[1:] {
			if raw, ok := strings.CutPrefix(f, "avg10="); ok {
				if n, ok := measurement(raw); ok && n <= 100 {
					return &n
				}
			}
		}
	}
	return nil
}

func measurement(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(raw, 64)
	return v, err == nil && v >= 0 && !math.IsInf(v, 0)
}

func readPerformance(proc string) performance {
	root := proc + "/pressure/"
	p := performance{CPU: pressure(root + "cpu"), Memory: pressure(root + "memory"), IO: pressure(root + "io"), Goroutines: runtime.NumGoroutine()}
	for _, line := range lines(proc + "/loadavg") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			break
		}
		var avg [3]float64
		for i := range avg {
			v, ok := measurement(fields[i])
			if !ok {
				return p
			}
			avg[i] = v
		}
		p.Load = &avg
		break
	}
	return p
}

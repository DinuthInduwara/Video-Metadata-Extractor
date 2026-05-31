package progress

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type Stats struct {
	Frame      int64
	FPS        float64
	TotalSize  int64
	OutTime    time.Duration
	OutTimeUs  int64
	DupFrames  int64
	DropFrames int64
	Speed      float64
	Progress   string
}

type Reporter interface {
	Report(stats Stats)
}

type LogReporter struct{}

func (l LogReporter) Report(stats Stats) {
	pctStr := stats.Progress
	if pctStr == "" {
		pctStr = "?"
	}
	fmt.Printf("  progress=%s%%  frame=%d  fps=%.1f  speed=%.1fx  out_time=%s\n",
		pctStr, stats.Frame, stats.FPS, stats.Speed, stats.OutTime.Truncate(time.Millisecond))
}

func Parse(r io.Reader, reporter Reporter) error {
	scanner := bufio.NewScanner(r)
	var stats Stats
	keysSeen := 0

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "progress=") {
			if keysSeen > 0 {
				if reporter != nil {
					reporter.Report(stats)
				}
			}
			stats = Stats{}
			keysSeen = 0

			val := strings.TrimPrefix(line, "progress=")
			stats.Progress = val
			keysSeen++
			continue
		}

		var parseErr error
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		_ = val

		switch key {
		case "frame":
			stats.Frame, parseErr = strconv.ParseInt(val, 10, 64)
		case "fps":
			stats.FPS, parseErr = strconv.ParseFloat(val, 64)
		case "total_size":
			if val != "N/A" {
				stats.TotalSize, parseErr = strconv.ParseInt(val, 10, 64)
			}
		case "out_time_us":
			stats.OutTimeUs, parseErr = strconv.ParseInt(val, 10, 64)
		case "out_time_ms":
			ms, err := strconv.ParseInt(val, 10, 64)
			if err == nil {
				stats.OutTime = time.Duration(ms) * time.Millisecond
			}
		case "out_time":
			stats.OutTime, parseErr = parseTime(val)
		case "dup_frames":
			stats.DupFrames, parseErr = strconv.ParseInt(val, 10, 64)
		case "drop_frames":
			stats.DropFrames, parseErr = strconv.ParseInt(val, 10, 64)
		case "speed":
			val = strings.TrimSuffix(val, "x")
			stats.Speed, parseErr = strconv.ParseFloat(val, 64)
		default:
			continue
		}

		if parseErr != nil {
			fmt.Printf("warn: failed to parse %s=%s: %v\n", key, val, parseErr)
		}
		keysSeen++
	}

	if keysSeen > 0 && reporter != nil {
		reporter.Report(stats)
	}

	return scanner.Err()
}

func parseTime(t string) (time.Duration, error) {
	parts := strings.Split(t, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("invalid time format: %s", t)
	}

	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, err
	}

	secParts := strings.Split(parts[2], ".")
	s, err := strconv.Atoi(secParts[0])
	if err != nil {
		return 0, err
	}

	ns := 0
	if len(secParts) == 2 {
		frac := secParts[1]
		for len(frac) < 9 {
			frac += "0"
		}
		if len(frac) > 9 {
			frac = frac[:9]
		}
		ns, _ = strconv.Atoi(frac)
	}

	d := time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute +
		time.Duration(s)*time.Second +
		time.Duration(ns)*time.Nanosecond

	return d, nil
}

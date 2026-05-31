package sprite

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"video-meta-extractor/internal/progress"
)

const (
	DefaultSegDur   = 5 * time.Minute
	Cols            = 10
	Rows            = 20
	TotalThumbnails = Cols * Rows
	ThumbWidth      = 160
	ThumbHeight     = 90
)

type Segment struct {
	Index    int
	StartSec float64
	EndSec   float64
	Sprite   string
}

type GenerateResult struct {
	Segments []Segment
}

type Options struct {
	OutputDir   string
	VideoPath   string
	SegmentDur  time.Duration
	Concurrency int
	Reporter    progress.Reporter
}

func Generate(ctx context.Context, opts Options) (*GenerateResult, error) {
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	dur, err := probeDuration(opts.VideoPath)
	if err != nil {
		return nil, fmt.Errorf("probe duration: %w", err)
	}

	segDur := opts.SegmentDur
	if segDur <= 0 {
		segDur = DefaultSegDur
	}

	totalSegs := int(math.Ceil(dur / segDur.Seconds()))

	type segResult struct {
		idx     int
		segment Segment
		err     error
	}

	sem := make(chan struct{}, opts.Concurrency)
	if cap(sem) == 0 {
		sem = make(chan struct{}, 1)
	}

	resultCh := make(chan segResult, totalSegs)
	var wg sync.WaitGroup

	for i := 0; i < totalSegs; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				resultCh <- segResult{idx: idx, err: ctx.Err()}
				return
			}

			startSec := float64(idx) * segDur.Seconds()
			chunkDur := segDur.Seconds()
			if startSec+chunkDur > dur {
				chunkDur = dur - startSec
			}

			spriteName := fmt.Sprintf("sprite_%03d.jpg", idx)
			spritePath := filepath.Join(opts.OutputDir, spriteName)

			err := generateSprite(ctx, opts.VideoPath, startSec, chunkDur, spritePath, opts.Reporter)
			resultCh <- segResult{
				idx: idx,
				segment: Segment{
					Index:    idx,
					StartSec: startSec,
					EndSec:   startSec + chunkDur,
					Sprite:   spriteName,
				},
				err: err,
			}
		}(i)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	results := make([]segResult, 0, totalSegs)
	for r := range resultCh {
		results = append(results, r)
	}

	sort.Slice(results, func(i, j int) bool { return results[i].idx < results[j].idx })

	segments := make([]Segment, 0, len(results))
	for _, r := range results {
		if r.err != nil {
			return nil, fmt.Errorf("segment %d: %w", r.idx, r.err)
		}
		segments = append(segments, r.segment)
	}

	return &GenerateResult{Segments: segments}, nil
}

func generateSprite(ctx context.Context, videoPath string, startSec, chunkDur float64, outPath string, reporter progress.Reporter) error {
	fpsInterval := chunkDur / float64(TotalThumbnails)
	vf := fmt.Sprintf("fps=1/%.4f,scale=%d:%d,tile=%dx%d", fpsInterval, ThumbWidth, ThumbHeight, Cols, Rows)

	args := []string{
		"-ss", fmt.Sprintf("%.3f", startSec),
		"-i", videoPath,
		"-t", fmt.Sprintf("%.3f", chunkDur),
		"-progress", "pipe:1",
		"-vf", vf,
		"-frames:v", "1",
		"-update", "1",
		"-q:v", "5",
		"-y",
		outPath,
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}

	parseErr := progress.Parse(stdout, reporter)

	waitErr := cmd.Wait()

	if parseErr != nil {
		return fmt.Errorf("parse progress: %w", parseErr)
	}
	if waitErr != nil {
		stderrOut := strings.TrimSpace(stderr.String())
		if stderrOut != "" {
			return fmt.Errorf("ffmpeg: %s: %w", stderrOut, waitErr)
		}
		return fmt.Errorf("ffmpeg: %w", waitErr)
	}

	return nil
}

func probeDuration(videoPath string) (float64, error) {
	stat, err := os.Stat(videoPath)
	if err != nil {
		return 0, fmt.Errorf("stat input: %w", err)
	}
	if stat.IsDir() {
		return 0, fmt.Errorf("input '%s' is a directory, not a video file", videoPath)
	}

	args := []string{
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	}

	cmd := exec.Command("ffprobe", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		stderrOut := strings.TrimSpace(stderr.String())
		if stderrOut != "" {
			return 0, fmt.Errorf("ffprobe: %s: %w", stderrOut, err)
		}
		return 0, fmt.Errorf("ffprobe: %w", err)
	}

	var dur float64
	if _, err := fmt.Sscanf(string(out), "%f", &dur); err != nil {
		return 0, fmt.Errorf("parse duration from '%s': %w", string(out), err)
	}

	return dur, nil
}

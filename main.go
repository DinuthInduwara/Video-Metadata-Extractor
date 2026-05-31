package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"video-meta-extractor/internal/progress"
	"video-meta-extractor/internal/sprite"
	"video-meta-extractor/internal/vtt"
)

func main() {
	videoPath := flag.String("input", "", "Path to input video file (required)")
	outputDir := flag.String("output", "output", "Directory for sprite sheets and VTT")
	segDurMin := flag.Int("segment", 5, "Segment duration in minutes")
	concurrency := flag.Int("concurrency", 4, "Max concurrent FFmpeg processes")
	silent := flag.Bool("silent", false, "Suppress FFmpeg progress output")
	flag.Parse()

	if *videoPath == "" {
		fmt.Fprintf(os.Stderr, "Usage: %s -input <video> [options]\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(1)
	}

	var reporter progress.Reporter
	if !*silent {
		reporter = progress.LogReporter{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		log.Println("interrupt received, shutting down...")
		cancel()
	}()

	segDur := time.Duration(*segDurMin) * time.Minute

	log.Printf("processing: %s", *videoPath)
	log.Printf("output dir: %s", *outputDir)
	log.Printf("segment duration: %v, concurrency: %d", segDur, *concurrency)

	genResult, err := sprite.Generate(ctx, sprite.Options{
		OutputDir:   *outputDir,
		VideoPath:   *videoPath,
		SegmentDur:  segDur,
		Concurrency: *concurrency,
		Reporter:    reporter,
	})
	if err != nil {
		log.Fatalf("sprite generation failed: %v", err)
	}

	spriteFiles := make([]string, len(genResult.Segments))
	for _, seg := range genResult.Segments {
		spriteFiles[seg.Index] = seg.Sprite
	}

	vttGen := vtt.New(vtt.Config{
		SegmentDuration: segDur.Seconds(),
		GridCols:        sprite.Cols,
		GridRows:        sprite.Rows,
		ThumbWidth:      sprite.ThumbWidth,
		ThumbHeight:     sprite.ThumbHeight,
	})

	totalDur := genResult.Segments[len(genResult.Segments)-1].EndSec - genResult.Segments[0].StartSec

	vttContent, err := vttGen.Generate(spriteFiles, genResult.Segments[0].StartSec, totalDur)
	if err != nil {
		log.Fatalf("vtt generation failed: %v", err)
	}

	vttPath := filepath.Join(*outputDir, "thumbnails.vtt")
	if err := os.WriteFile(vttPath, []byte(vttContent), 0644); err != nil {
		log.Fatalf("write vtt: %v", err)
	}

	log.Printf("done: %d sprites, vtt written to %s", len(genResult.Segments), vttPath)
}

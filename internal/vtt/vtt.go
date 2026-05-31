package vtt

import (
	"fmt"
	"math"
	"strings"
)

type SpriteRef struct {
	SpriteFile string
	X          int
	Y          int
	W          int
	H          int
}

type Entry struct {
	StartSec float64
	EndSec   float64
	Sprite   SpriteRef
}

type Config struct {
	SegmentDuration   float64
	GridCols          int
	GridRows          int
	ThumbWidth        int
	ThumbHeight       int
	ThumbInterval     float64
}

type Generator struct {
	cfg Config
}

func New(cfg Config) *Generator {
	return &Generator{cfg: cfg}
}

func (g *Generator) Generate(spriteFiles []string, startSec float64, totalDuration float64) (string, error) {
	if g.cfg.ThumbInterval <= 0 {
		g.cfg.ThumbInterval = g.cfg.SegmentDuration / float64(g.cfg.GridCols*g.cfg.GridRows)
	}

	entries := g.buildEntries(spriteFiles, startSec, totalDuration)
	return g.render(entries), nil
}

func (g *Generator) buildEntries(spriteFiles []string, startSec, totalDuration float64) []Entry {
	thumbsPerSprite := g.cfg.GridCols * g.cfg.GridRows
	interval := g.cfg.ThumbInterval
	totalThumbs := int(math.Ceil(totalDuration / interval))

	entries := make([]Entry, 0, totalThumbs)

	for i := 0; i < totalThumbs; i++ {
		spriteIdx := i / thumbsPerSprite
		if spriteIdx >= len(spriteFiles) {
			break
		}

		localIdx := i % thumbsPerSprite
		col := localIdx % g.cfg.GridCols
		row := localIdx / g.cfg.GridCols

		tStart := startSec + float64(i)*interval
		tEnd := tStart + interval
		if tEnd > startSec+totalDuration {
			tEnd = startSec + totalDuration
		}

		entries = append(entries, Entry{
			StartSec: tStart,
			EndSec:   tEnd,
			Sprite: SpriteRef{
				SpriteFile: spriteFiles[spriteIdx],
				X:          col * g.cfg.ThumbWidth,
				Y:          row * g.cfg.ThumbHeight,
				W:          g.cfg.ThumbWidth,
				H:          g.cfg.ThumbHeight,
			},
		})
	}

	return entries
}

func (g *Generator) render(entries []Entry) string {
	var sb strings.Builder
	sb.WriteString("WEBVTT\n")
	sb.WriteString("NOTE\n")
	sb.WriteString("Thumbnail sprite metadata for video.\n\n")

	for _, e := range entries {
		startTS := formatVTTTime(e.StartSec)
		endTS := formatVTTTime(e.EndSec)

		sb.WriteString(fmt.Sprintf("%s --> %s\n", startTS, endTS))
		sb.WriteString(fmt.Sprintf("%s#xywh=%d,%d,%d,%d\n\n",
			e.Sprite.SpriteFile,
			e.Sprite.X, e.Sprite.Y,
			e.Sprite.W, e.Sprite.H,
		))
	}

	return sb.String()
}

func formatVTTTime(sec float64) string {
	h := int(sec) / 3600
	m := (int(sec) % 3600) / 60
	s := math.Mod(sec, 60.0)
	return fmt.Sprintf("%02d:%02d:%06.3f", h, m, s)
}

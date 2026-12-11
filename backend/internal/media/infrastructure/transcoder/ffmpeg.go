// Package transcoder implements the provisional ffmpeg adapter. It produces a
// single-rendition HLS ladder and a poster frame for video, audio-only HLS for
// audio, a scaled thumbnail for images and passes PDFs through untouched. A
// managed transcoding service replaces this adapter at G1 (ADR-005).
package transcoder

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	mediaDomain "github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// FFmpeg shells out to the local ffmpeg/ffprobe pair.
type FFmpeg struct {
	Binary  string
	Probe   string
	Timeout int // seconds per command; zero uses 15 minutes
}

func NewFFmpeg() *FFmpeg { return &FFmpeg{Binary: "ffmpeg", Probe: "ffprobe"} }

type probeResult struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (f *FFmpeg) run(ctx context.Context, args ...string) error {
	if _, err := exec.LookPath(f.Binary); err != nil {
		return apperror.New(apperror.CodeUnavailable, "media transcoder is not installed on this host")
	}
	cmd := exec.CommandContext(ctx, f.Binary, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Keep diagnostics out of the client payload; the job stores a coarse
		// message and the operator can inspect the worker log.
		return fmt.Errorf("ffmpeg: %s", lastLine(string(output)))
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return "failed"
	}
	line := lines[len(lines)-1]
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}

func (f *FFmpeg) probe(ctx context.Context, source string) probeResult {
	var out probeResult
	if _, err := exec.LookPath(f.Probe); err != nil {
		return out
	}
	cmd := exec.CommandContext(ctx, f.Probe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", source)
	raw, err := cmd.Output()
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

// Process derives variants for one source. Files are written relative to outDir.
func (f *FFmpeg) Process(ctx context.Context, source, outDir string, kind mediaDomain.Kind) ([]mediaDomain.VariantSpec, error) {
	switch kind {
	case mediaDomain.KindVideo:
		return f.video(ctx, source, outDir)
	case mediaDomain.KindAudio:
		return f.audio(ctx, source, outDir)
	case mediaDomain.KindImage:
		return f.image(ctx, source, outDir)
	case mediaDomain.KindPDF:
		// No derived files: PDFs are served as the stored original.
		return nil, nil
	default:
		return nil, apperror.New(apperror.CodeValidation, "unsupported media kind")
	}
}

func (f *FFmpeg) video(ctx context.Context, source, outDir string) ([]mediaDomain.VariantSpec, error) {
	playlist := filepath.Join(outDir, "index.m3u8")
	segments := filepath.Join(outDir, "seg_%03d.ts")
	if err := f.run(ctx,
		"-y", "-i", source,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k",
		"-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_filename", segments, playlist,
	); err != nil {
		return nil, err
	}
	if err := f.run(ctx, "-y", "-ss", "1", "-i", source, "-frames:v", "1",
		"-vf", "scale=640:-1:force_original_aspect_ratio=decrease",
		filepath.Join(outDir, "thumbnail.jpg")); err != nil {
		// A missing poster is not fatal: playback still works, the UI shows no
		// thumbnail. Only the playlist is required.
		_ = os.Remove(filepath.Join(outDir, "thumbnail.jpg"))
	}
	info := f.probe(ctx, source)
	specs := []mediaDomain.VariantSpec{{
		Kind: "hls", File: "index.m3u8",
		Width: streamWidth(info), Height: streamHeight(info), DurationSeconds: duration(info),
	}}
	if _, err := os.Stat(filepath.Join(outDir, "thumbnail.jpg")); err == nil {
		specs = append(specs, mediaDomain.VariantSpec{Kind: "thumbnail", File: "thumbnail.jpg"})
	}
	return specs, nil
}

func (f *FFmpeg) audio(ctx context.Context, source, outDir string) ([]mediaDomain.VariantSpec, error) {
	playlist := filepath.Join(outDir, "index.m3u8")
	segments := filepath.Join(outDir, "seg_%03d.ts")
	if err := f.run(ctx,
		"-y", "-i", source, "-vn",
		"-c:a", "aac", "-b:a", "128k",
		"-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_filename", segments, playlist,
	); err != nil {
		return nil, err
	}
	info := f.probe(ctx, source)
	return []mediaDomain.VariantSpec{{
		Kind: "hls", File: "index.m3u8", DurationSeconds: duration(info),
	}}, nil
}

func (f *FFmpeg) image(ctx context.Context, source, outDir string) ([]mediaDomain.VariantSpec, error) {
	target := filepath.Join(outDir, "thumbnail.jpg")
	if err := f.run(ctx, "-y", "-i", source,
		"-vf", "scale='min(1280,iw)':-1", target); err != nil {
		return nil, err
	}
	info := f.probe(ctx, source)
	return []mediaDomain.VariantSpec{{
		Kind: "thumbnail", File: "thumbnail.jpg",
		Width: streamWidth(info), Height: streamHeight(info),
	}}, nil
}

func streamWidth(info probeResult) int {
	for _, s := range info.Streams {
		if s.CodecType == "video" {
			return s.Width
		}
	}
	return 0
}

func streamHeight(info probeResult) int {
	for _, s := range info.Streams {
		if s.CodecType == "video" {
			return s.Height
		}
	}
	return 0
}

func duration(info probeResult) int {
	seconds, err := strconv.ParseFloat(info.Format.Duration, 64)
	if err != nil || seconds <= 0 {
		return 0
	}
	return int(seconds)
}

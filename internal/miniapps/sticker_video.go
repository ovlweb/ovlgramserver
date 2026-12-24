package miniapps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/domain"
)

var probes = make(chan struct{}, 2)

func videoArt(ctx context.Context, data []byte, dim int) (artwork, error) {
	bad := errors.New("Use silent VP9 WebM up to 512 KiB, 3 seconds and 30 fps. Emoji must be 100 × 100, stickers up to 512 × 512.")
	if len(data) > 512<<10 || !bytes.Contains(data[:min(128, len(data))], []byte("webm")) {
		return artwork{}, bad
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	select {
	case probes <- struct{}{}:
		defer func() { <-probes }()
	case <-ctx.Done():
		return artwork{}, ctx.Err()
	}
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-max_alloc", "16777216", "-protocol_whitelist", "pipe", "-f", "matroska", "-show_entries", "stream=codec_name,codec_type,width,height,avg_frame_rate,r_frame_rate:format=duration", "-of", "json", "pipe:0")
	cmd.Stdin = bytes.NewReader(data)
	b, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return artwork{}, errors.New("Video import requires FFmpeg on the server.")
	}
	var v struct {
		Streams []struct {
			Codec         string `json:"codec_name"`
			Type          string `json:"codec_type"`
			Width, Height int
			Rate          string `json:"avg_frame_rate"`
			Nominal       string `json:"r_frame_rate"`
		}
		Format struct{ Duration string }
	}
	if err != nil || json.Unmarshal(b, &v) != nil || len(v.Streams) != 1 {
		return artwork{}, bad
	}
	s := v.Streams[0]
	duration, err := strconv.ParseFloat(v.Format.Duration, 64)
	if s.Rate == "0/0" || s.Rate == "" {
		s.Rate = s.Nominal
	}
	n, d, _ := strings.Cut(s.Rate, "/")
	num, _ := strconv.Atoi(n)
	den, _ := strconv.Atoi(d)
	if s.Type != "video" || s.Codec != "vp9" || err != nil || duration <= 0 || duration > 3 || math.IsNaN(duration) || num <= 0 || den <= 0 || float64(num)/float64(den) > 30 || s.Width < 1 || s.Height < 1 || s.Width > dim || s.Height > dim || (dim == 100 && (s.Width != 100 || s.Height != 100)) {
		return artwork{}, bad
	}
	return artwork{data: data, mime: "video/webm", attr: domain.DocumentAttribute{Kind: domain.DocAttrVideo, W: s.Width, H: s.Height, NoSound: true, VideoCodec: "vp9", Duration: duration}}, nil
}

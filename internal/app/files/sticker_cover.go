package files

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os/exec"
	"time"

	"telesrv/internal/domain"
	"telesrv/internal/lottieraster"
)

var coverWorkers = make(chan struct{}, 2)

// StickerCover renders only the requested pack icon, never replacing its full artwork.
func (s *Service) StickerCover(ctx context.Context, doc domain.Document) []byte {
	for _, size := range doc.Thumbs {
		if size.Kind == domain.PhotoSizeKindCached && len(size.Bytes) > 0 && size.W >= 90 {
			return size.Bytes
		}
	}
	select {
	case coverWorkers <- struct{}{}:
		defer func() { <-coverWorkers }()
	case <-ctx.Done():
		return nil
	}
	data, ok := s.readStickerMaterialBlob(ctx, doc)
	if !ok {
		return nil
	}
	switch doc.MimeType {
	case stickerMaterialMimeWebP:
		if len(data) <= 512<<10 {
			return data
		}
	case stickerMaterialMimeTGS:
		r, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			return nil
		}
		defer r.Close()
		raw, e := io.ReadAll(io.LimitReader(r, 2<<20+1))
		if e != nil || len(raw) > 2<<20 {
			return nil
		}
		png, _ := lottieraster.RenderPNG(raw, 112)
		return png
	case stickerMaterialMimeWebM:
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-max_alloc", "16777216", "-protocol_whitelist", "pipe", "-threads", "1", "-f", "matroska", "-i", "pipe:0", "-frames:v", "1", "-vf", "scale=112:112:force_original_aspect_ratio=decrease", "-f", "image2pipe", "-c:v", "png", "pipe:1")
		cmd.Stdin = bytes.NewReader(data)
		png, _ := cmd.Output()
		return png
	}
	return nil
}

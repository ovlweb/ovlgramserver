package miniapps

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/draw"
	"telesrv/internal/domain"
)

var stickerWorker = make(chan struct{}, 1)

type artwork struct {
	data        []byte
	mime        string
	attr        domain.DocumentAttribute
	file, emoji string
}
type packMetadata struct {
	Title     string
	ShortName string `json:"short_name"`
	Kind      string
	Thumbnail string
	TextColor bool `json:"text_color"`
	Items     []struct{ File, Emoji string }
}

func stickerZIP(ctx context.Context, raw []byte, dim int) ([]artwork, error) {
	return readStickerZIP(ctx, raw, dim, &packMetadata{})
}
func readStickerZIP(ctx context.Context, raw []byte, dim int, meta *packMetadata) ([]artwork, error) {
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil || len(z.File) > 420 {
		return nil, errors.New("Invalid ZIP or too many entries.")
	}
	limit := domain.MaxStickerSetItems
	if dim == 100 {
		limit = domain.MaxEmojiSetItems
	}
	var items []artwork
	seen := map[string]bool{}
	var size, encoded int
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := strings.ToLower(f.Name)
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__macosx/") || path.Base(name) == ".ds_store" {
			continue
		}
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || !f.Mode().IsRegular() || seen[name] || f.UncompressedSize64 > 4<<20 {
			return nil, fmt.Errorf("Check duplicate names, file size (4 MiB each) and pack size (%d items).", limit)
		}
		seen[name] = true
		r, e := f.Open()
		if e != nil {
			return nil, errors.New("Cannot read ZIP entry.")
		}
		data, e := io.ReadAll(io.LimitReader(r, (4<<20)+1))
		r.Close()
		size += len(data)
		if e != nil || len(data) > 4<<20 || size > 32<<20 {
			return nil, errors.New("Damaged entry or over 32 MiB unpacked.")
		}
		if name == "pack.json" {
			if len(data) > 256<<10 || json.Unmarshal(data, meta) != nil || len(meta.Items) == 0 || (meta.Kind != "emoji" && meta.Kind != "stickers") || (meta.Kind == "emoji") != (dim == 100) {
				return nil, errors.New("Check pack.json and choose the matching pack type.")
			}
			continue
		}
		if len(items) >= limit {
			return nil, fmt.Errorf("Maximum %d items.", limit)
		}
		a, e := convertArt(ctx, data, dim)
		a.file = name
		if e != nil {
			return nil, fmt.Errorf("%s · %w", path.Base(f.Name), e)
		}
		if len(items) > 0 && items[0].mime != a.mime {
			return nil, errors.New("Separate static, TGS and video packs.")
		}
		encoded += len(a.data)
		if encoded > 32<<20 {
			return nil, errors.New("Converted pack exceeds 32 MiB.")
		}
		items = append(items, a)
	}
	if len(items) == 0 {
		return nil, errors.New("The ZIP has no artwork.")
	}
	if seen["pack.json"] {
		byName := make(map[string]artwork, len(items))
		for _, a := range items {
			byName[a.file] = a
		}
		ordered := make([]artwork, 0, len(items))
		meta.Thumbnail = strings.ToLower(meta.Thumbnail)
		if _, ok := byName[meta.Thumbnail]; !ok && meta.Thumbnail != "" {
			return nil, errors.New("Cover must reference a pack item.")
		}
		for _, entry := range meta.Items {
			key := strings.ToLower(entry.File)
			a, ok := byName[key]
			a.emoji = strings.TrimSpace(entry.Emoji)
			if !ok || !domain.ValidStickerSetEmoji(a.emoji) {
				return nil, errors.New("Check artwork names and matching emoji in pack.json.")
			}
			ordered = append(ordered, a)
			delete(byName, key)
		}
		if len(byName) != 0 {
			return nil, errors.New("List every file in pack.json.")
		}
		items = ordered
	}
	return items, nil
}
func convertArt(ctx context.Context, data []byte, dim int) (artwork, error) {
	if bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return videoArt(ctx, data, dim)
	}
	if bytes.HasPrefix(data, []byte{31, 139}) {
		bad := errors.New("Invalid animated sticker.")
		r, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			return artwork{}, bad
		}
		defer r.Close()
		b, e := io.ReadAll(io.LimitReader(r, (2<<20)+1))
		var anim struct {
			V      string
			W, H   int
			Layers []json.RawMessage
		}
		if e != nil || len(b) > 2<<20 || json.Unmarshal(b, &anim) != nil || anim.V == "" || anim.W < 1 || anim.H < 1 || anim.W > 512 || anim.H > 512 || len(anim.Layers) == 0 {
			return artwork{}, bad
		}
		return artwork{data: data, mime: "application/x-tgsticker", attr: domain.DocumentAttribute{Kind: domain.DocAttrImageSize, W: anim.W, H: anim.H}}, nil
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || (format != "png" && format != "jpeg" && format != "webp") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return artwork{}, errors.New("Use static PNG, JPEG or WebP up to 2048 px, TGS or VP9 WebM.")
	}
	if format == "webp" && len(data) > 20 && string(data[12:16]) == "VP8X" && data[20]&2 != 0 {
		return artwork{}, errors.New("Animated WebP is unsupported.")
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return artwork{}, errors.New("Corrupt image.")
	}
	wOut, hOut := cfg.Width, cfg.Height
	if format != "webp" || cfg.Width > 512 || cfg.Height > 512 {
		wOut, hOut = dim, dim
		dst := image.NewNRGBA(image.Rect(0, 0, dim, dim))
		scale := max(cfg.Width, cfg.Height)
		w, h := max(1, cfg.Width*dim/scale), max(1, cfg.Height*dim/scale)
		draw.CatmullRom.Scale(dst, image.Rect(0, 0, w, h).Add(image.Pt((dim-w)/2, (dim-h)/2)), src, src.Bounds(), draw.Src, nil)
		var out bytes.Buffer
		if e = nativewebp.Encode(&out, dst, nil); e != nil {
			return artwork{}, errors.New("Cannot encode image.")
		}
		data = out.Bytes()
	}
	if len(data) > 512<<10 {
		return artwork{}, errors.New("Converted image exceeds 512 KiB.")
	}
	return artwork{data: data, mime: "image/webp", attr: domain.DocumentAttribute{Kind: domain.DocAttrImageSize, W: wOut, H: hOut}}, nil
}

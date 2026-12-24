package files

import (
	"bytes"
	"context"
	"image"
	"image/png"

	"golang.org/x/image/draw"

	"telesrv/internal/domain"
)

func (s *Service) addStaticStickerPreview(ctx context.Context, doc *domain.Document, data []byte) (bool, error) {
	if photoSizesHaveRaster(doc.Thumbs) {
		return false, nil
	}
	if data == nil {
		var ok bool
		data, ok = s.readStickerMaterialBlob(ctx, *doc)
		if !ok {
			return false, nil
		}
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, nil
	}
	const edge = 90
	bounds := src.Bounds()
	divisor := max(bounds.Dx(), bounds.Dy())
	if divisor < 1 {
		return false, nil
	}
	preview := image.NewNRGBA(image.Rect(0, 0, max(1, bounds.Dx()*edge/divisor), max(1, bounds.Dy()*edge/divisor)))
	draw.CatmullRom.Scale(preview, preview.Bounds(), src, bounds, draw.Src, nil)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, preview); err != nil {
		return false, err
	}
	thumb, ok, err := s.seedRasterFallbackThumb(ctx, doc.ID, encoded.Bytes(), &SeedStats{})
	if err != nil || !ok {
		return false, err
	}
	doc.Thumbs = append(doc.Thumbs, thumb)
	return true, s.ensureSeedCachedThumbBlobs(ctx, *doc, &SeedStats{})
}

// RepairStaticEmojiPreviews covers imported and user-created packs from older
// releases, including packs that do not have a source export on disk.
func (s *Service) RepairStaticEmojiPreviews(ctx context.Context) (int, error) {
	sets, err := s.media.ListStickerSets(ctx, domain.StickerSetKindEmoji)
	if err != nil {
		return 0, err
	}
	seen := make(map[int64]bool)
	var repaired int
	for _, set := range sets {
		ids := make([]int64, 0, len(set.DocumentIDs))
		for _, id := range set.DocumentIDs {
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		docs, err := s.media.GetDocuments(ctx, ids)
		if err != nil {
			return repaired, err
		}
		for _, doc := range docs {
			if doc.StickerSetMaterialMime() != stickerMaterialMimeWebP {
				continue
			}
			changed, err := s.addStaticStickerPreview(ctx, &doc, nil)
			if err != nil {
				return repaired, err
			}
			if !changed {
				continue
			}
			if err := s.media.PutDocument(ctx, doc); err != nil {
				return repaired, err
			}
			repaired++
		}
	}
	return repaired, nil
}

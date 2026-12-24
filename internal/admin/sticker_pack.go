package admin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"telesrv/internal/app/giftpack"
	"telesrv/internal/domain"
)

type stickerPackManifest struct {
	TextColor bool              `json:"text_color"`
	Thumbnail string            `json:"thumbnail"`
	Title     string            `json:"title"`
	ShortName string            `json:"short_name"`
	Kind      string            `json:"kind"`
	Items     []stickerPackItem `json:"items"`
}

type stickerPackItem struct {
	File     string `json:"file"`
	Emoji    string `json:"emoji"`
	Keywords string `json:"keywords,omitempty"`
}

func (s *Service) importStickerPack(ctx context.Context, req CreateStickerSetRequest) (CommandResult, error) {
	archive, err := giftpack.NewZipAssetResolver(req.Data)
	if err != nil {
		return CommandResult{}, fmt.Errorf("%w: %v", domain.ErrStickerSetFileInvalid, err)
	}
	raw, err := archive.Manifest()
	if err != nil || len(raw) > 128<<10 {
		return CommandResult{}, fmt.Errorf("%w: the archive needs a pack.json", domain.ErrStickerSetFileInvalid)
	}
	var pack stickerPackManifest
	if err := json.Unmarshal(raw, &pack); err != nil {
		return CommandResult{}, fmt.Errorf("%w: invalid pack.json: %v", domain.ErrStickerSetFileInvalid, err)
	}
	kind := domain.StickerSetKind(pack.Kind)
	if (kind != domain.StickerSetKindStickers && kind != domain.StickerSetKindEmoji) || pack.Kind != req.Kind {
		return CommandResult{}, fmt.Errorf("%w: choose the matching stickers or emoji section", domain.ErrStickerSetTypeInvalid)
	}
	if strings.TrimSpace(pack.ShortName) == "" {
		return CommandResult{}, domain.ErrStickerSetShortNameInvalid
	}
	if len(pack.Items) == 0 || len(pack.Items) > domain.StickerSetItemLimit(kind) {
		return CommandResult{}, fmt.Errorf("%w: pack must contain between 1 and %d items", domain.ErrStickerSetFileInvalid, domain.StickerSetItemLimit(kind))
	}
	payload := struct {
		CreateStickerSetRequest
		ArchiveSHA256 string `json:"archive_sha256"`
	}{req, fmt.Sprintf("%x", sha256.Sum256(req.Data))}
	return s.runCommand(ctx, req.CommandMeta, ActionCreateStickerSet, 0, domain.Peer{}, payload, func() (CommandResult, error) {
		if err := s.stickerSets.ValidateAdminCreateStickerSet(ctx, pack.Title, pack.ShortName, pack.Items[0].Emoji, kind); err != nil {
			return CommandResult{}, err
		}
		total := 0
		files := make([][]byte, len(pack.Items))
		seen := make(map[string]bool, len(pack.Items))
		for i, item := range pack.Items {
			if !fs.ValidPath(item.File) || seen[item.File] || !domain.ValidStickerSetEmoji(strings.TrimSpace(item.Emoji)) {
				return CommandResult{}, fmt.Errorf("%w: invalid item %d", domain.ErrStickerSetFileInvalid, i+1)
			}
			seen[item.File] = true
			data, err := archive.Open(item.File)
			total += len(data)
			if err != nil || int64(total) > domain.MaxStickerMaterialDocumentSize {
				return CommandResult{}, fmt.Errorf("%w: missing asset %q or archive exceeds 20 MiB unpacked", domain.ErrStickerSetFileInvalid, item.File)
			}
			if _, ok := s.stickerSets.ValidateStickerMaterialUpload(path.Base(item.File), data); !ok {
				return CommandResult{}, fmt.Errorf("%w: unsupported or invalid asset %q", domain.ErrStickerSetFileInvalid, item.File)
			}
			files[i] = data
		}
		if pack.Thumbnail != "" && !seen[pack.Thumbnail] {
			return CommandResult{}, domain.ErrStickerSetFileInvalid
		}
		details := map[string]any{"title": pack.Title, "short_name": pack.ShortName, "kind": pack.Kind, "count": len(pack.Items)}
		if req.DryRun {
			return CommandResult{Message: "pack validated", Details: details}, nil
		}
		var thumb domain.Document
		items := make([]domain.StickerSetItemInput, 0, len(pack.Items))
		for i, item := range pack.Items {
			doc, err := s.stickerSets.AdminUploadStickerMaterial(ctx, path.Base(item.File), files[i])
			if err != nil {
				return CommandResult{Details: details}, err
			}
			if i == 0 || item.File == pack.Thumbnail {
				thumb = doc
			}
			items = append(items, domain.StickerSetItemInput{
				DocumentID: doc.ID, DocumentAccessHash: doc.AccessHash, Emoji: item.Emoji, Keywords: item.Keywords,
			})
		}
		set, _, err := s.stickerSets.AdminCreateStickerSet(ctx, domain.CreateStickerSetRequest{
			ThumbDocumentID: thumb.ID, ThumbAccessHash: thumb.AccessHash, TextColor: kind == domain.StickerSetKindEmoji && pack.TextColor, Title: pack.Title, ShortName: pack.ShortName, Kind: kind, Items: items,
		})
		if err != nil {
			return CommandResult{Details: details}, err
		}
		details["set_id"] = fmt.Sprintf("%d", set.ID)
		details["short_name"] = set.ShortName
		return CommandResult{Message: "pack imported", Details: details}, nil
	})
}

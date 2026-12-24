package miniapps

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"

	_ "golang.org/x/image/webp"
	"telesrv/internal/domain"
)

type StickerStudio interface {
	ListCreatedStickerSets(context.Context, int64, int64, int) ([]domain.StickerSet, int, error)
	CheckStickerSetShortName(context.Context, string) (bool, error)
	CreateDocumentFromBytes(context.Context, []byte, domain.DocumentSpec) (domain.Document, error)
	CreateStickerSet(context.Context, domain.CreateStickerSetRequest) (domain.StickerSet, []domain.Document, error)
	RenameStickerSet(context.Context, int64, domain.StickerSetRef, string) (domain.StickerSet, []domain.Document, error)
	AddStickerToSet(context.Context, int64, domain.StickerSetRef, domain.StickerSetItemInput) (domain.StickerSet, []domain.Document, error)
	ResolveStickerSet(context.Context, domain.StickerSetRef) (domain.StickerSet, []domain.Document, bool, error)
}

func (h *Handler) stickers(w http.ResponseWriter, r *http.Request) {
	apiHeaders(w)
	u, ok := h.authenticate(w, r, domain.StickersBotUserID)
	if !ok {
		return
	}
	ctx := r.Context()
	svc := h.cfg.Stickers
	if r.Method == "GET" {
		if name := r.URL.Query().Get("cover"); name != "" {
			set, docs, found, e := svc.ResolveStickerSet(ctx, domain.StickerSetRef{Kind: domain.StickerSetRefByShortName, ShortName: name})
			if e != nil || !found || set.Deleted || set.CreatorUserID != u.ID || len(docs) == 0 {
				writeError(w, 404, "NO_COVER", "Pack unavailable.")
				return
			}
			doc := docs[0]
			for _, d := range docs {
				if d.ID == set.ThumbDocumentID {
					doc = d
					break
				}
			}
			var url string
			if provider, ok := svc.(interface {
				StickerCover(context.Context, domain.Document) []byte
			}); ok {
				data := provider.StickerCover(ctx, doc)
				if mime := http.DetectContentType(data); len(data) > 0 && (mime == "image/png" || mime == "image/webp" || mime == "image/jpeg") {
					url = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
				}
			}
			writeJSON(w, 200, map[string]string{"url": url})
			return
		}
		sets, total, e := svc.ListCreatedStickerSets(ctx, u.ID, 0, domain.MaxCreatedStickerSets)
		if e != nil {
			h.internalError(w, "list sticker packs", e)
			return
		}
		// The store caps each page, but owners can have more than one page.
		for len(sets) > 0 && len(sets) < total {
			offset := sets[len(sets)-1].ID
			next, _, err := svc.ListCreatedStickerSets(ctx, u.ID, offset, domain.MaxCreatedStickerSets)
			if err != nil {
				h.internalError(w, "list sticker packs", err)
				return
			}
			if len(next) == 0 || next[0].ID >= offset {
				break
			}
			sets = append(sets, next...)
		}
		packs := []map[string]any{}
		for _, set := range sets {
			packs = append(packs, map[string]any{"adaptive": set.TextColor, "name": set.ShortName, "title": set.Title, "count": set.Count, "emoji": set.Emojis || set.Kind == domain.StickerSetKindEmoji})
		}
		writeJSON(w, 200, map[string]any{"packs": packs, "total": total})
		return
	}
	if r.Method != "POST" {
		methodNotAllowed(w, "POST")
		return
	}
	if !h.allowWrite(w, u.ID) {
		return
	}
	q := r.URL.Query()
	name := strings.TrimSpace(q.Get("name"))
	title := strings.TrimSpace(q.Get("title"))
	ref := domain.StickerSetRef{Kind: domain.StickerSetRefByShortName, ShortName: name}
	action := q.Get("action")
	emoji := q.Get("kind") == "emoji"
	fail := func(msg string) { writeError(w, 400, "INVALID_PACK", msg) }
	if action != "create" {
		set, _, found, e := svc.ResolveStickerSet(ctx, ref)
		if e != nil || !found || set.CreatorUserID != u.ID || set.Deleted {
			fail("Choose a pack you own.")
			return
		}
		emoji = set.Emojis || set.Kind == domain.StickerSetKindEmoji
		if action == "rename" {
			if _, _, e = svc.RenameStickerSet(ctx, u.ID, ref, title); e != nil {
				fail("Check the new title.")
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		if action != "add" {
			fail("Unknown action.")
			return
		}
	}
	dim := 512
	if emoji {
		dim = 100
	}
	var meta packMetadata
	var art []artwork
	var e error
	if q.Get("zip") == "1" {
		if action != "create" {
			fail("Import ZIPs as new packs.")
			return
		}
		select {
		case stickerWorker <- struct{}{}:
			defer func() { <-stickerWorker }()
		default:
			fail("Another pack is processing. Try again shortly.")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 24<<20))
		if err != nil {
			fail("ZIP must be under 24 MiB.")
			return
		}
		art, e = readStickerZIP(ctx, data, dim, &meta)
		if e != nil {
			fail(e.Error())
			return
		}
	} else {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			fail("Artwork exceeds 4 MiB.")
			return
		}
		item, err := convertArt(ctx, data, dim)
		if err != nil {
			fail(err.Error())
			return
		}
		art = []artwork{item}
	}
	if action == "create" {
		if title == "" {
			title = strings.TrimSpace(meta.Title)
		}
		if name == "" {
			name = strings.TrimSpace(meta.ShortName)
		}
		if free, e := svc.CheckStickerSetShortName(ctx, name); e != nil || !free || title == "" || len([]rune(title)) > domain.MaxStickerSetTitleLen {
			fail("Check the title and choose an available short name.")
			return
		}
	}
	if art[0].emoji == "" && !domain.ValidStickerSetEmoji(q.Get("emoji")) {
		fail("Choose a matching emoji.")
		return
	}
	var thumb domain.Document
	items := make([]domain.StickerSetItemInput, 0, len(art))
	for _, a := range art {
		doc, err := svc.CreateDocumentFromBytes(ctx, a.data, domain.DocumentSpec{MimeType: a.mime, Attributes: []domain.DocumentAttribute{a.attr}})
		if err != nil {
			fail("Artwork could not be saved.")
			return
		}
		if thumb.ID == 0 || a.file == meta.Thumbnail {
			thumb = doc
		}
		if a.emoji == "" {
			a.emoji = q.Get("emoji")
		}
		items = append(items, domain.StickerSetItemInput{DocumentID: doc.ID, DocumentAccessHash: doc.AccessHash, Emoji: a.emoji})
	}
	if action == "add" {
		_, _, e = svc.AddStickerToSet(ctx, u.ID, ref, items[0])
	} else {
		kind := domain.StickerSetKindStickers
		if emoji {
			kind = domain.StickerSetKindEmoji
		}
		_, _, e = svc.CreateStickerSet(ctx, domain.CreateStickerSetRequest{CreatorUserID: u.ID, Title: title, ShortName: name, Kind: kind, Items: items, TextColor: emoji && (meta.TextColor || q.Get("adaptive") == "1"), ThumbDocumentID: thumb.ID, ThumbAccessHash: thumb.AccessHash})
	}
	if e != nil {
		if errors.Is(e, domain.ErrStickerSetShortNameInvalid) {
			fail("Choose a valid short name.")
			return
		}
		fail("Check the pack type, file and matching emoji.")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "count": len(items)})
}

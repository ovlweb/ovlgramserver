package files

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"

	"telesrv/internal/domain"
)

// Optional integration check using the output of prepare-telegram-import.py.
func TestExportedStickerCovers(t *testing.T) {
	root := os.Getenv("TEST_PACKS")
	if root == "" {
		t.Skip("set TEST_PACKS to a featured export")
	}
	paths, _ := filepath.Glob(filepath.Join(root, "*", "*.zip"))
	if len(paths) == 0 {
		t.Fatal("no exports")
	}
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(newFakeMediaStore(), blobs, 2, WithVideoThumbnailer(nil))
	ctx := context.Background()
	for _, path := range paths {
		func() {
			z, err := zip.OpenReader(path)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			read := func(key string) []byte {
				f, err := z.Open(key)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				b, err := io.ReadAll(f)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			var m struct {
				Thumbnail, Kind, Title string
				Name                   string `json:"short_name"`
				Adaptive               bool   `json:"text_color"`
			}
			if err := json.Unmarshal(read("pack.json"), &m); err != nil {
				t.Fatal(err)
			}
			doc, err := s.AdminUploadStickerMaterial(ctx, m.Thumbnail, read(m.Thumbnail))
			if err != nil {
				t.Error(path, err)
				return
			}
			set, docs, err := s.CreateStickerSet(ctx, domain.CreateStickerSetRequest{Title: m.Title, ShortName: m.Name, Kind: domain.StickerSetKind(m.Kind), CreatorUserID: 123, TextColor: m.Adaptive, ThumbDocumentID: doc.ID, ThumbAccessHash: doc.AccessHash, Items: []domain.StickerSetItemInput{{DocumentID: doc.ID, DocumentAccessHash: doc.AccessHash, Emoji: "⭐"}}})
			if err != nil || len(docs) != 1 || set.ThumbDocumentID != docs[0].ID || set.TextColor != m.Adaptive {
				t.Error(path, err)
				return
			}
			data := s.StickerCover(ctx, docs[0])
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Error(path, err)
				return
			}
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < img.Bounds().Dx(); x++ {
					_, _, _, a := img.At(x, y).RGBA()
					if a > 0 {
						return
					}
				}
			}
			t.Errorf("empty cover %s", path)
		}()
	}
}

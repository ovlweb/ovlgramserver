package miniapps

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"telesrv/internal/domain"
	"testing"
)

func TestStickerExportCorpus(t *testing.T) {
	root := os.Getenv("TEST_PACKS")
	if root == "" {
		t.Skip("set TEST_PACKS to a featured export")
	}
	paths, _ := filepath.Glob(filepath.Join(root, "*", "*.zip"))
	if len(paths) == 0 {
		t.Fatal("missing export")
	}
	count, adaptive := 0, 0
	for _, path := range paths {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		dim := 512
		if filepath.Base(filepath.Dir(path)) == "emoji" {
			dim = 100
		}
		var m packMetadata
		art, e := readStickerZIP(context.Background(), raw, dim, &m)
		if e != nil {
			t.Errorf("%s: %v", path, e)
			continue
		}
		if len(m.Items) != len(art) || m.Thumbnail == "" {
			t.Error(path)
		}
		count += len(art)
		if m.TextColor {
			adaptive++
		}
	}
	t.Logf("%d packs, %d items, %d adaptive", len(paths), count, adaptive)
}
func TestStickerWebM(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool)
		}
	}
	file := filepath.Join(t.TempDir(), "video.webm")
	if b, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=red:size=100x100:rate=25", "-t", "1", "-an", "-c:v", "libvpx-vp9", file).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	data, _ := os.ReadFile(file)
	a, e := convertArt(context.Background(), data, 100)
	if e != nil || a.attr.Kind != domain.DocAttrVideo || !bytes.Equal(a.data, data) || !a.attr.NoSound {
		t.Fatal(e, a.attr)
	}
	if _, e = convertArt(context.Background(), data[:32], 100); e == nil {
		t.Fatal("truncated video")
	}
}
func TestStickerZIPMetadata(t *testing.T) {
	art := func(name string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		f, _ := z.Create("pack.json")
		f.Write([]byte(`{"kind":"emoji","items":[{"file":"` + name + `","emoji":"⭐"}],"thumbnail":"a.webm"}`))
		z.Close()
		return b.Bytes()
	}
	if _, e := stickerZIP(context.Background(), art("missing.webp"), 100); e == nil {
		t.Fatal("missing file accepted")
	}
}

type importStudio struct {
	StickerStudio
	req   domain.CreateStickerSetRequest
	docs  []domain.Document
	cover int64
}

func (s *importStudio) CheckStickerSetShortName(_ context.Context, name string) (bool, error) {
	return name == "skytest", nil
}
func (s *importStudio) CreateDocumentFromBytes(_ context.Context, b []byte, spec domain.DocumentSpec) (domain.Document, error) {
	d := domain.Document{ID: int64(len(s.docs) + 1), AccessHash: 7, MimeType: spec.MimeType, Attributes: spec.Attributes}
	s.docs = append(s.docs, d)
	return d, nil
}
func (s *importStudio) CreateStickerSet(_ context.Context, req domain.CreateStickerSetRequest) (domain.StickerSet, []domain.Document, error) {
	s.req = req
	return domain.StickerSet{}, s.docs, nil
}
func (s *importStudio) ResolveStickerSet(_ context.Context, _ domain.StickerSetRef) (domain.StickerSet, []domain.Document, bool, error) {
	return domain.StickerSet{CreatorUserID: s.req.CreatorUserID, ThumbDocumentID: s.req.ThumbDocumentID}, s.docs, true, nil
}
func (s *importStudio) StickerCover(_ context.Context, d domain.Document) []byte {
	s.cover = d.ID
	return []byte("\x89PNG\r\n\x1a\n")
}
func TestSignedPackImportAndCover(t *testing.T) {
	env := newTestEnv(t)
	s := &importStudio{}
	env.h.cfg.Stickers = s
	env.h.cfg.Tokens = env.svc
	ctx := context.Background()
	if _, e := env.svc.EnsureBuiltinWebAppSecret(ctx, domain.StickersBotUserID); e != nil {
		t.Fatal(e)
	}
	token, e := env.svc.BuiltinWebAppToken(ctx, domain.StickersBotUserID)
	if e != nil {
		t.Fatal(e)
	}
	owner := env.user("+771109", "Owner")
	launch := env.launch(token, owner.ID, env.now)
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, name := range []string{"a.png", "b.png"} {
		w, _ := z.Create(name)
		png.Encode(w, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	}
	w, _ := z.Create("pack.json")
	w.Write([]byte(`{"title":"Sky","short_name":"skytest","kind":"emoji","text_color":true,"thumbnail":"a.png","items":[{"file":"b.png","emoji":"🌟"},{"file":"a.png","emoji":"✨"}]}`))
	z.Close()
	const path = "/miniapps/api/stickers/packs"
	req := httptest.NewRequest("POST", path+"?action=create&kind=emoji&zip=1", &data)
	req.Header.Set("Authorization", "tma "+launch)
	rec := httptest.NewRecorder()
	env.h.ServeHTTP(rec, req)
	if rec.Code != 200 || !s.req.TextColor || s.req.Title != "Sky" || len(s.req.Items) != 2 || s.req.Items[0].Emoji != "🌟" || s.req.ThumbDocumentID != 2 {
		t.Fatal(rec.Code, rec.Body.String(), s.req)
	}
	cover := env.do("GET", path+"?cover=skytest", launch, nil)
	if cover.code != 200 || s.cover != 2 || !strings.Contains(cover.raw, "data:image/png") {
		t.Fatal(cover.raw)
	}
	other := env.user("+771110", "Other")
	if r := env.do("GET", path+"?cover=skytest", env.launch(token, other.ID, env.now), nil); r.code != 404 {
		t.Fatal(r.code)
	}
}

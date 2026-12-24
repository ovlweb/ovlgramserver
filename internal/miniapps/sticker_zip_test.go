package miniapps

import (
	"archive/zip"
	"bytes"
	"context"
	"golang.org/x/image/webp"
	"image"
	"image/png"
	"testing"
)

func TestPackReader(t *testing.T) {
	var img bytes.Buffer
	png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 128, 72)))
	zipData := func(names ...string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, name := range names {
			w, _ := z.Create(name)
			if name == "broken.png" {
				w.Write([]byte("invalid"))
			} else {
				w.Write(img.Bytes())
			}
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		return b.Bytes()
	}
	for _, dim := range []int{100, 512} {
		art, e := stickerZIP(context.Background(), zipData("1.png", "folder/2.png", "__MACOSX/item"), dim)
		if e != nil || len(art) != 2 {
			t.Fatal(e)
		}
		for _, a := range art {
			cfg, e := webp.DecodeConfig(bytes.NewReader(a.data))
			if e != nil || cfg.Width != dim || cfg.Height != dim {
				t.Fatal(cfg, e)
			}
		}
	}
	for _, name := range []string{"broken.png", "../name.png", "1.PNG"} {
		if _, e := stickerZIP(context.Background(), zipData("1.png", name), 512); e == nil {
			t.Fatal(name)
		}
	}
}

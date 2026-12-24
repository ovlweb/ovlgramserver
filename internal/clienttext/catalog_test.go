package clienttext

import (
	"context"
	"encoding/json"
	"io/fs"
	"telesrv/internal/domain"
	"testing"
)

func TestAllCatalogs(t *testing.T) {
	names, _ := fs.Glob(files, "catalog/*.json")
	if len(names) != 36 {
		t.Fatalf("expected 36 client languages, got %d", len(names))
	}
	for _, f := range names {
		data, _ := files.ReadFile(f)
		var d Text
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatal(f, err)
		}
		if f == "catalog/en.json" {
			continue
		}
		for _, s := range []string{"Send", "New emoji", "My bots", "Buy Premium", "Edit profile", "Verification", "Moderation", "Ask a question", "Publish page", "Command hosting", "Deployment hosting"} {
			if d[s] == "" {
				t.Fatal(f, s)
			}
		}
	}
	for input, expected := range map[string]string{"zh_TW": "zh-hant", "pt-PT": "pt-br", "uk-UA": "uk", "ru-RU": "ru", "zh-CN": "zh-hans", "unknown": "en", "": "ar"} {
		ctx := With(context.Background(), domain.ClientSessionMetadata{LangCode: input, SystemLangCode: "ar"})
		if Locale(ctx) != expected {
			t.Fatal(input, Locale(ctx))
		}
	}
}

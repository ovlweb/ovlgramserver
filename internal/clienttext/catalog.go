// Package clienttext serves the same offline catalogs to service bots and their web apps.
package clienttext

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"telesrv/internal/domain"
	"unicode"
)

//go:embed catalog/*.json
var files embed.FS

//go:embed locale.js
var Browser []byte

type key struct{}
type Text map[string]string

var cache sync.Map

func Normalize(v string) string {
	v = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), "_", "-"))
	base, _, _ := strings.Cut(v, "-")
	switch base {
	case "zh":
		if strings.Contains(v, "-hant") || v == "zh-tw" || v == "zh-hk" || v == "zh-mo" {
			return "zh-hant"
		}
		return "zh-hans"
	case "pt":
		return "pt-br"
	case "iw":
		return "he"
	case "in":
		return "id"
	case "no":
		return "nb"
	}
	if len(base) != 2 || base[0] < 'a' || base[0] > 'z' || base[1] < 'a' || base[1] > 'z' {
		return "en"
	}
	return base
}

func Locale(ctx context.Context) string {
	code, _ := ctx.Value(key{}).(string)
	if code == "" {
		return "en"
	}
	return code
}
func With(ctx context.Context, session ...domain.ClientSessionMetadata) context.Context {
	if len(session) == 0 {
		return ctx
	}
	code := Normalize(session[0].ClientLocale())
	if _, err := fs.Stat(files, "catalog/"+code+".json"); err != nil {
		code = "en"
	}
	return context.WithValue(ctx, key{}, code)
}
func For(ctx context.Context) Text {
	code := Locale(ctx)
	if code == "en" {
		return nil
	}
	if v, ok := cache.Load(code); ok {
		return v.(Text)
	}
	b, _ := files.ReadFile("catalog/" + code + ".json")
	var t Text
	if json.Unmarshal(b, &t) != nil {
		return nil
	}
	cache.Store(code, t)
	return t
}
func Serve(w http.ResponseWriter, r *http.Request) {
	data, e := files.ReadFile("catalog/" + Normalize(r.URL.Query().Get("lang")) + ".json")
	if e != nil {
		data = []byte("{}")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
func (t Text) Translate(s string) string {
	if len(t) == 0 || s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = t.line(line)
	}
	return strings.Join(lines, "\n")
}
func (t Text) line(line string) string {
	core := strings.TrimSpace(line)
	if core == "" {
		return line
	}
	if strings.HasPrefix(core, "/") {
		for _, sep := range []string{" - ", " — "} {
			if a, b, ok := strings.Cut(line, sep); ok {
				return a + sep + t.line(b)
			}
		}
		return line
	}
	// Keep leading emoji, keyboard symbols and indentation intact.
	core = strings.TrimLeftFunc(core, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || r == '-' || r == '\ufe0f' || r == '•' || r == '«' || r == '»' || r == '\u200d'
	})
	if core == "" || strings.HasPrefix(core, "@") {
		return line
	}
	if v := t[core]; v != "" {
		return strings.Replace(line, core, v, 1)
	}
	for _, sep := range []string{": ", " · ", " — ", " • "} {
		if a, b, ok := strings.Cut(core, sep); ok {
			if v := t[a+strings.TrimSpace(sep)]; v != "" && sep == ": " {
				return strings.Replace(line, core, v+" "+b, 1)
			}
			if v := t[a]; v != "" {
				return strings.Replace(line, core, v+sep+b, 1)
			}
		}
	}
	return line
}

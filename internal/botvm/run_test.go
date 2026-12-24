package botvm

import (
	"archive/zip"
	"context"
	"io/fs"
	"os"
	"testing"
)

func TestGuest(t *testing.T) {
	root := os.Getenv("TEST_BOTVM")
	if root == "" {
		t.Skip("guest images required")
	}
	for _, files := range []map[string]string{
		{"main.py": "import json,sys,os,lib;assert os.getuid()==65534; print(lib.msg+json.load(sys.stdin)['text'])", "lib.py": "msg='Hello '"},
		{"main.js": "console.log(require('demo')+JSON.parse(require('fs').readFileSync(0)).text)", "node_modules/demo/index.js": "module.exports='Hello '"},
	} {
		src := map[string][]byte{}
		for k, v := range files {
			src[k] = []byte(v)
		}
		out, e := Run(context.Background(), root, src, Event{Text: "world"}, Limits{2, 384})
		if e != nil || out != "Hello world" {
			t.Fatal(e, out)
		}
	}
	if _, e := Run(context.Background(), root, map[string][]byte{"main.py": []byte("while True: pass")}, Event{}, Limits{1, 320}); e == nil {
		t.Fatal("CPU limit")
	}
}

func TestUploadedExamples(t *testing.T) {
	root := os.Getenv("TEST_BOTVM")
	if root == "" {
		t.Skip("guest images required")
	}
	for lang, expected := range map[string]string{"Python": "Word count: 2", "Node": "Character count: 11"} {
		z, e := zip.OpenReader("../../../" + lang + "-bot.zip")
		if e != nil {
			t.Fatal(e)
		}
		src := map[string][]byte{}
		for _, f := range z.File {
			if f.Name == "bot.json" {
				continue
			}
			b, e := fs.ReadFile(&z.Reader, f.Name)
			if e != nil {
				t.Fatal(e)
			}
			src[f.Name] = b
		}
		z.Close()
		answer, e := Run(context.Background(), root, src, Event{Text: "hello world"}, Limits{2, 384})
		if e != nil || answer != expected {
			t.Fatal(lang, e, answer)
		}
	}
}

// Package botvm runs one event in a disposable, single-core ARM Linux guest.
package botvm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var slots = make(chan struct{}, 1)

type Limits struct{ CPU, RAM int }
type Event struct {
	LanguageCode string `json:"language_code,omitempty"`
	Text         string `json:"text"`
	UserID       int64  `json:"user_id"`
	BotID        int64  `json:"bot_id"`
}
type console struct{ bytes.Buffer }

func (c *console) Write(p []byte) (int, error) {
	if c.Len()+len(p) > 32768 {
		return 0, errors.New("console limit")
	}
	return c.Buffer.Write(p)
}
func (c *console) ReadFrom(r io.Reader) (int64, error) { return io.Copy(struct{ io.Writer }{c}, r) }
func Run(ctx context.Context, root string, files map[string][]byte, ev Event, limits Limits) (string, error) {
	if limits.CPU < 1 || limits.CPU > 5 || limits.RAM < 320 || limits.RAM > 768 {
		return "", errors.New("invalid guest limits")
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		return "", errors.New("bot workers busy, retry shortly")
	}
	lang := "python"
	_, js := files["main.js"]
	_, py := files["main.py"]
	if js == py {
		return "", errors.New("include exactly one main.py or main.js")
	}
	if js {
		lang = "node"
	}
	switch backend(root) {
	case "native":
		return native(ctx, lang, files, ev, limits)
	case "podman":
		return container(ctx, lang, files, ev, limits)
	case "vm":
	default:
		return "", errors.New("worker disabled")
	}
	f, e := os.CreateTemp("", "bot-init-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	base, e := os.Open(filepath.Join(root, lang+".gz"))
	if e != nil {
		return "", errors.New("bot runtime not installed")
	}
	n, e := io.Copy(f, base)
	base.Close()
	if e != nil {
		return "", e
	}
	// Linux searches for the next newc header at a four-byte boundary.
	if pad := (4 - n%4) % 4; pad > 0 {
		if _, e = f.Write(make([]byte, pad)); e != nil {
			return "", e
		}
	}
	var b bytes.Buffer
	added := map[string]bool{}
	put := func(name string, mode int, data []byte) {
		if added[name] {
			return
		}
		added[name] = true
		fmt.Fprintf(&b, "070701%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x", len(added), mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(name)+1, 0)
		b.WriteString(name)
		b.WriteByte(0)
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
		b.Write(data)
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
	}
	input, _ := json.Marshal(ev)
	put("event", 0100444, append(input, '\n'))
	put("cpu", 0100444, []byte(strconv.Itoa(limits.CPU)))
	for name, data := range files {
		if name == "." || !fs.ValidPath(name) || strings.ContainsRune(name, 0) || len(name) > 180 {
			return "", errors.New("invalid guest path")
		}
		dir := "bot"
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			dir += "/" + part
			put(dir, 0040555, nil)
		}
		put("bot/"+name, 0100444, data)
	}
	put("TRAILER!!!", 0, nil)
	if _, e = f.Write(b.Bytes()); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(limits.CPU+3)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/opt/homebrew/bin/qemu-system-aarch64", "-nodefaults", "-no-user-config", "-M", "virt,accel=hvf", "-cpu", "host", "-smp", "1", "-m", strconv.Itoa(limits.RAM), "-nic", "none", "-display", "none", "-monitor", "none", "-serial", "stdio", "-no-reboot", "-kernel", filepath.Join(root, "Image"), "-initrd", f.Name(), "-append", "console=ttyAMA0 panic=1 quiet nokaslr")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/var/empty"}
	cmd.Dir = "/"
	var output console
	cmd.Stdout = &output
	cmd.Stderr = &output
	if e = cmd.Run(); e != nil || ctx.Err() != nil {
		return "", errors.New("guest failed or timed out")
	}
	for _, line := range strings.Split(output.String(), "\n") {
		if val, ok := strings.CutPrefix(line, "BOT_RESULT "); ok {
			data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(val))
			result := strings.TrimSpace(string(data))
			if err == nil && utf8.Valid(data) && !strings.ContainsRune(result, 0) && len(result) > 0 && len(result) <= 4096 {
				return result, nil
			}
		}
	}
	return "", errors.New("no valid reply. Check dependencies, resource limits and stdout (1–4096 UTF-8 bytes)")
}

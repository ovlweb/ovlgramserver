package botvm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Containers are local, rootless Linux Podman only. Never fall back to the host interpreter.
type Capabilities struct {
	Backend string `json:"backend"`
	Python  bool   `json:"python"`
	Node    bool   `json:"node"`
}

var detected sync.Map

func backend(root string) string {
	b, err := os.ReadFile(filepath.Join(root, "backend"))
	if os.IsNotExist(err) {
		if runtime.GOOS == "darwin" {
			return "vm"
		}
		return "podman"
	}
	if err == nil {
		switch strings.TrimSpace(string(b)) {
		case "native":
			return "native"
		case "podman":
			return "podman"
		case "vm":
			return "vm"
		}
	}
	return "off"
}
func Detect(root string) Capabilities {
	return detectOnce(root)()
}
func detectOnce(root string) func() Capabilities {
	v, _ := detected.LoadOrStore(root, sync.OnceValue(func() Capabilities {
		c := Capabilities{Backend: backend(root)}
		if c.Backend == "off" || c.Backend == "podman" && runtime.GOOS != "linux" {
			return c
		}
		for file, code := range map[string]string{"main.py": "print('ready')", "main.js": "console.log('ready')"} {
			reply, e := Run(context.Background(), root, map[string][]byte{file: []byte(code)}, Event{}, Limits{2, 384})
			if e == nil && reply == "ready" {
				if file == "main.py" {
					c.Python = true
				} else {
					c.Node = true
				}
			}
		}
		if !c.Python || !c.Node {
			time.AfterFunc(time.Minute, func() { detected.Delete(root) })
		}
		return c
	}))
	return v.(func() Capabilities)
}
func container(ctx context.Context, lang string, files map[string][]byte, ev Event, l Limits) (string, error) {
	fail := errors.New("rootless Podman worker unavailable, timed out or returned invalid output")
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return "", fail
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.CPU+4)*time.Second)
	defer cancel()
	const bin = "/usr/bin/podman"
	info, e := exec.CommandContext(ctx, bin, "--remote=false", "info", "--format", "{{.Host.Security.Rootless}} {{.Host.CgroupsVersion}}").Output()
	if e != nil || strings.TrimSpace(string(info)) != "true v2" {
		return "", fail
	}
	dir, e := os.MkdirTemp("", "hosted-worker-")
	if e != nil {
		return "", fail
	}
	defer os.RemoveAll(dir)
	// Only the freshly created code directory is mounted. Its parent stays private.
	work := filepath.Join(dir, "src")
	for name, b := range files {
		if !fs.ValidPath(name) || name == "." {
			return "", fail
		}
		target := filepath.Join(work, name)
		if os.MkdirAll(filepath.Dir(target), 0755) != nil || os.WriteFile(target, b, 0444) != nil {
			return "", fail
		}
	}
	mem := strconv.Itoa(l.RAM) + "m"
	args := []string{"--remote=false", "run", "--rm", "--pull=never", "--network=none", "--read-only", "--read-only-tmpfs=false", "--tmpfs=/tmp:size=4m,nosuid,nodev,noexec", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=32", "--memory=" + mem, "--memory-swap=" + mem, "--cpus=1", "--timeout=" + strconv.Itoa(l.CPU+1), "--ulimit=cpu=" + strconv.Itoa(l.CPU), "--ulimit=nofile=64:64", "--log-driver=none", "--user=65534:65534", "--volume=" + work + ":/bot:ro,Z", "--workdir=/bot", "-i"}
	if lang == "python" {
		args = append(args, "--env=PYTHONPATH=/bot/lib", "--entrypoint=python3", "docker.io/library/python:3.12-alpine", "-B", "main.py")
	} else {
		args = append(args, "--entrypoint=node", "docker.io/library/node:24-alpine", "main.js")
	}
	in, _ := json.Marshal(ev)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = bytes.NewReader(append(in, '\n'))
	var output console
	cmd.Stdout = &output
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil {
		return "", fail
	}
	text := strings.TrimSpace(output.String())
	if len(text) == 0 || len(text) > 4096 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", fail
	}
	return text, nil
}

package botvm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// One transient user unit per event. Never launch uploaded code outside bwrap.
func native(ctx context.Context, lang string, files map[string][]byte, ev Event, l Limits) (string, error) {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return "", errors.New("native workers require a non-root Linux user service")
	}
	controllers, err := os.ReadFile(fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service/cgroup.controllers", os.Geteuid(), os.Geteuid()))
	if err != nil {
		return "", errors.New("worker requires a delegated systemd user manager")
	}
	for _, name := range []string{"cpu", "memory", "pids"} {
		if !strings.Contains(" "+strings.TrimSpace(string(controllers))+" ", " "+name+" ") {
			return "", fmt.Errorf("missing cgroup controller %s", name)
		}
	}
	for _, path := range []string{"/usr/bin/systemd-run", "/usr/bin/bwrap", "/usr/bin/" + map[string]string{"python": "python3", "node": "node"}[lang]} {
		if _, e := os.Stat(path); e != nil {
			return "", fmt.Errorf("worker missing %s", path)
		}
	}
	dir, e := os.MkdirTemp("", "bot-event-")
	if e != nil {
		return "", errors.New("cannot stage worker files")
	}
	defer os.RemoveAll(dir)
	for name, data := range files {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || name == "." {
			return "", errors.New("invalid package path")
		}
		p := filepath.Join(dir, name)
		if os.MkdirAll(filepath.Dir(p), 0700) != nil || os.WriteFile(p, data, 0400) != nil {
			return "", errors.New("cannot stage package")
		}
	}
	sec := strconv.Itoa(l.CPU)
	args := []string{"--user", "--quiet", "--wait", "--pipe", "--collect", "-p", "MemoryMax=" + strconv.Itoa(l.RAM) + "M", "-p", "MemorySwapMax=0", "-p", "CPUQuota=75%", "-p", "TasksMax=24", "-p", "LimitCPU=" + sec, "-p", "LimitNOFILE=64", "-p", "LimitCORE=0", "-p", "RuntimeMaxSec=" + strconv.Itoa(l.CPU*2+1), "-p", "TimeoutStopSec=1", "-p", "NoNewPrivileges=yes",
		"/usr/bin/bwrap", "--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session", "--cap-drop", "ALL", "--clearenv", "--setenv", "PATH", "/usr/bin", "--setenv", "LANG", "C.UTF-8", "--ro-bind", "/usr", "/usr", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/bin", "/bin", "--proc", "/proc", "--dev", "/dev", "--ro-bind", dir, "/bot", "--chdir", "/bot", "--remount-ro", "/"}
	if lang == "python" {
		args = append(args, "--setenv", "PYTHONPATH", "/bot/lib", "/usr/bin/python3", "-B", "main.py")
	} else {
		args = append(args, "/usr/bin/node", "--max-old-space-size="+strconv.Itoa(l.RAM/2), "main.js")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(2*l.CPU+4)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/systemd-run", args...)
	runtimeDir := "/run/user/" + strconv.Itoa(os.Geteuid())
	cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDir, "DBUS_SESSION_BUS_ADDRESS=unix:path="+runtimeDir+"/bus")
	in, _ := json.Marshal(ev)
	cmd.Stdin = bytes.NewReader(append(in, '\n'))
	var out console
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("worker timed out")
		}
		return "", errors.New("native worker failed. Check the entry point, dependencies and resource limits, then run the Ubuntu worker check")
	}
	s := strings.TrimSpace(out.String())
	if s == "" || len(s) > 4096 || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return "", errors.New("print one UTF-8 reply of 1–4096 bytes to stdout")
	}
	return s, nil
}

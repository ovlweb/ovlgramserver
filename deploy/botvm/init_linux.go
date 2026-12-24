//go:build linux

// PID 1 for the single-use, networkless bot VM.
package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func main() {
	defer syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	syscall.Mount("devtmpfs", "/dev", "devtmpfs", 0, "")
	syscall.Mount("proc", "/proc", "proc", 0, "")
	cpu, _ := os.ReadFile("/cpu")
	n, _ := strconv.Atoi(strings.TrimSpace(string(cpu)))
	if n < 1 || n > 5 {
		return
	}
	if syscall.Mount("tmpfs", "/tmp", "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "size=4m,mode=1777") != nil {
		return
	}
	cmd := exec.Command("/usr/bin/python3", "-B", "-s", "main.py")
	if _, e := os.Stat("/bot/main.js"); e == nil {
		cmd = exec.Command("/usr/bin/node", "--max-old-space-size=96", "main.js")
	}
	cmd.Dir = "/bot"
	cmd.Env = []string{"HOME=/tmp", "PATH=/usr/bin", "PYTHONUTF8=1", "PYTHONPATH=/bot/lib", "LANG=C.UTF-8"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	f, e := os.Open("/event")
	if e != nil {
		return
	}
	cmd.Stdin = f
	out, _ := cmd.StdoutPipe()
	var log bytes.Buffer
	cmd.Stderr = io.MultiWriter(&capped{b: &log})
	if syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: uint64(n), Max: uint64(n)}) != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("start", err)
		return
	}
	b, e := io.ReadAll(io.LimitReader(out, 8193))
	out.Close()
	if err := cmd.Wait(); err != nil || e != nil || len(b) > 8192 {
		fmt.Println("BOT_ERROR", base64.StdEncoding.EncodeToString(log.Bytes()))
		return
	}
	fmt.Println("BOT_RESULT", base64.StdEncoding.EncodeToString(b))
}

type capped struct{ b *bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len() < 2048 {
		c.b.Write(p[:min(len(p), 2048-c.b.Len())])
	}
	return len(p), nil
}

// Package video is SAM video: TV commercials and other videos between
// games, played by the MiSTer H264 core's player (github.com/owenb321/
// MiSTer_h264_decoder, release 1.1+). The player loads the H264 core
// itself, plays one file through the FPGA decoder with its sound, on HDMI
// or a 15 kHz CRT, and exits when the file ends. mplayer is not used.
package video

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// DefaultPlayer is where the H264 release puts its file player.
const DefaultPlayer = "/media/fat/h264player/h264player"

// ErrNoPlayer means the H264 core's player is not installed.
var ErrNoPlayer = errors.New("the MiSTer H264 video player is not installed (Add-ons > Video)")

// H264 runs `h264player play FILE`.
type H264 struct {
	Bin string // default DefaultPlayer
}

func (h H264) bin() string {
	if h.Bin == "" {
		return DefaultPlayer
	}
	return h.Bin
}

// Installed reports whether the player binary is there.
func (h H264) Installed() bool {
	st, err := os.Stat(h.bin())
	return err == nil && st.Mode()&0o111 != 0
}

// Play plays file to its end. Cancelling ctx stops the player with
// SIGTERM, which it handles; a player that does not exit within 3 s is
// killed. A file the player refuses (codec, size) returns an error at once.
func (h H264) Play(ctx context.Context, file string) error {
	if !h.Installed() {
		return ErrNoPlayer
	}
	cmd := exec.Command(h.bin(), "play", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr tail
	cmd.Stderr = &stderr
	// A child left holding stderr must not keep Wait from returning.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil && stderr.last() != "" {
			// Say why: "ui: the framebuffer: too small ..." beats "exit status 1".
			return fmt.Errorf("%w: %s", err, stderr.last())
		}
		return err
	case <-ctx.Done():
	}
	cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	}
	return ctx.Err()
}

// tail keeps the end of a player's error output.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}

// last is the last non-empty line.
func (t *tail) last() string {
	lines := bytes.Split(bytes.TrimSpace(t.b), []byte("\n"))
	return string(bytes.TrimSpace(lines[len(lines)-1]))
}

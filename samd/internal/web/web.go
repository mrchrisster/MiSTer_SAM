// Package web downloads over HTTPS with the system's curl. Go's own HTTP
// and TLS stack was about 3 MB of samd's 7 MB; the MiSTer ships curl, and
// SAM's scripts already use it.
package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Curl is the curl binary (tests may point it elsewhere).
var Curl = "curl"

// CABundles are where a MiSTer keeps its root certificates. Its curl looks
// only in /etc/ssl/certs, which holds one cacert.pem and no hash links, so
// it finds no roots unless it is told the file (what Go's TLS read itself).
var CABundles = []string{"/etc/ssl/certs/cacert.pem", "/etc/ssl/cert.pem", "/etc/ssl/certs/ca-certificates.crt"}

func caArgs() []string {
	for _, f := range CABundles {
		if st, err := os.Stat(f); err == nil && st.Size() > 0 {
			return []string{"--cacert", f}
		}
	}
	return nil
}

// Get writes url's body to w: following redirects, failing on an HTTP
// error status, giving up after timeout, and refusing a body over max
// bytes (0: no limit). Certificates are verified.
func Get(ctx context.Context, url string, timeout time.Duration, w io.Writer, max int64) error {
	args := []string{"-fsSL", "--connect-timeout", "15", "--retry", "2"}
	if timeout > 0 {
		args = append(args, "--max-time", strconv.Itoa(int(timeout.Seconds())))
	}
	if max > 0 {
		args = append(args, "--max-filesize", strconv.FormatInt(max, 10))
	}
	args = append(args, caArgs()...)
	cmd := exec.CommandContext(ctx, Curl, append(args, "--", url)...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = w, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		var ee *exec.ExitError
		if errors.As(err, &ee) && msg != "" {
			return fmt.Errorf("download %s: %s", url, strings.TrimPrefix(msg, "curl: "))
		}
		return fmt.Errorf("download %s: %w", url, err)
	}
	return nil
}

// GetFile downloads url into the file at dst, for a large file on a slow
// link (a video over 2.4 GHz Wi-Fi: Christoph's 138 MB at ~200 KB/s). It
// gives up only when the transfer stalls (under 4 KB/s for a minute) or
// after limit in all, and a dropped transfer resumes where it stopped
// instead of starting over (curl's own --retry restarts from byte 0:
// three tries of 300 s each had a session wait 15 minutes for nothing).
// A file over max bytes (0: no limit) is refused.
func GetFile(ctx context.Context, url, dst string, limit time.Duration, max int64) error {
	return GetFileMin(ctx, url, dst, limit, max, 4096)
}

// GetFileMin is GetFile giving up below minSpeed bytes a second over a
// minute instead of 4 KB/s.
func GetFileMin(ctx context.Context, url, dst string, limit time.Duration, max int64, minSpeed int) error {
	start := time.Now()
	var err error
	for try := 0; try < 5; try++ {
		left := limit - time.Since(start)
		if left < time.Second {
			break
		}
		args := []string{"-fsSL", "--connect-timeout", "15", "--speed-limit", strconv.Itoa(minSpeed), "--speed-time", "60",
			"--max-time", strconv.Itoa(int(left.Seconds())), "-o", dst}
		if max > 0 {
			args = append(args, "--max-filesize", strconv.FormatInt(max, 10))
		}
		if st, e := os.Stat(dst); e == nil && st.Size() > 0 {
			args = append(args, "-C", "-")
		}
		args = append(args, caArgs()...)
		cmd := exec.CommandContext(ctx, Curl, append(args, "--", url)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err = cmd.Run(); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimPrefix(strings.TrimSpace(stderr.String()), "curl: ")
		if msg != "" {
			err = fmt.Errorf("download %s: %s", url, msg)
		} else {
			err = fmt.Errorf("download %s: %w", url, err)
		}
		// 22: an HTTP error (404, 403); 63: over max. Trying again will not help.
		if c := cmd.ProcessState; c != nil && (c.ExitCode() == 22 || c.ExitCode() == 63) {
			return err
		}
	}
	if err == nil {
		err = fmt.Errorf("download %s: took longer than %v", url, limit)
	}
	return err
}

// Bytes is Get into memory.
func Bytes(ctx context.Context, url string, timeout time.Duration, max int64) ([]byte, error) {
	var b bytes.Buffer
	err := Get(ctx, url, timeout, &b, max)
	return b.Bytes(), err
}

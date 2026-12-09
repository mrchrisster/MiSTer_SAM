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

// Bytes is Get into memory.
func Bytes(ctx context.Context, url string, timeout time.Duration, max int64) ([]byte, error) {
	var b bytes.Buffer
	err := Get(ctx, url, timeout, &b, max)
	return b.Bytes(), err
}

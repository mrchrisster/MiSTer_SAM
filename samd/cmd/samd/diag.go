package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/screen"
)

// cmdDiag runs device checks: "screen" reads the scaler frame buffer
// twice and says whether the picture moved; "tls URL" fetches a URL with
// the system's certificates.
func cmdDiag(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: samd diag screen | tls URL")
	}
	switch args[0] {
	case "screen":
		s := &screen.Scaler{}
		if err := s.Open(); err != nil {
			return err
		}
		defer s.Close()
		a, err := s.Sample()
		if err != nil {
			return err
		}
		fmt.Printf("frame %dx%d\n", int(a[0])<<8|int(a[1]), int(a[2])<<8|int(a[3]))
		time.Sleep(2 * time.Second)
		b, err := s.Sample()
		if err != nil {
			return err
		}
		changed := 0
		for i := 4; i+2 < len(a) && i+2 < len(b); i += 3 {
			if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] {
				changed++
			}
		}
		fmt.Printf("%d of %d sampled pixels changed in 2 s\n", changed, (len(a)-4)/3)
		return nil
	case "tls":
		if len(args) < 2 {
			return fmt.Errorf("usage: samd diag tls URL")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, args[1], nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		fmt.Fprintf(os.Stdout, "%s, %d bytes read, certificate verified\n", resp.Status, n)
		return nil
	}
	return fmt.Errorf("unknown check %q", args[0])
}

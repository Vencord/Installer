package installer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

var httpClient = &http.Client{Timeout: 2 * time.Minute}

type Download struct {
	ctx      context.Context
	cancel   context.CancelFunc
	applying atomic.Bool
}

func NewDownload() *Download {
	ctx, cancel := context.WithCancel(context.Background())
	return &Download{ctx: ctx, cancel: cancel}
}

func (d *Download) CanCancel() bool {
	return !d.applying.Load()
}

func (d *Download) Cancel() {
	d.cancel()
}

// Cancellation stops at the last check before modifying live files.
func (d *Download) beginApply() error {
	d.applying.Store(true)
	return d.ctx.Err()
}

func (d *Download) fetch(url string, out *os.File, expected int64) error {
	req, err := http.NewRequestWithContext(d.ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	if expected <= 0 && res.ContentLength > 0 {
		expected = res.ContentLength
	}
	n, err := io.Copy(out, res.Body)
	if err != nil {
		return err
	}
	if n == 0 || (expected > 0 && n != expected) {
		return fmt.Errorf("incomplete download: received %d bytes, expected %d", n, expected)
	}
	return nil
}

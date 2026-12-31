// Package update discovers and installs stable Maki releases from GitHub.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/necsus/maki/internal/settings"
	"github.com/necsus/maki/internal/version"
)

const (
	repository = "github.com/necsus/maki"
	latestURL  = "https://api.github.com/repos/necsus/maki/releases/latest"
)

type Release struct {
	Tag        string `json:"tag_name"`
	Notes      string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func (r Release) URL() string { return "https://" + repository + "/releases/tag/" + r.Tag }

type Client struct {
	Current string
	http    *http.Client
	path    string
	initial os.FileInfo
}

func New() *Client {
	c := &Client{Current: version.Tag, http: &http.Client{CheckRedirect: releaseRedirect}}
	// Keep the identity from startup: another session may update this path.
	if exe, err := os.Executable(); err == nil {
		if path, err := filepath.EvalSymlinks(exe); err == nil {
			c.path = path
			c.initial, _ = identity(path)
		}
	}
	return c
}

// File.Stat captures the Windows file ID immediately; os.Stat can defer it
// until SameFile, at which point the path may already refer to a new binary.
func identity(path string) (os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

func releaseRedirect(req *http.Request, via []*http.Request) error {
	host := req.URL.Hostname()
	if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil ||
		(host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
		return http.ErrUseLastResponse
	}
	return nil
}

func (c *Client) Automatic() bool {
	if !version.Stable(c.Current) {
		return false
	}
	// An unreadable or invalid settings file keeps automatic checks disabled:
	// send no request when the opt-out cannot be verified.
	disabled, err := settings.NoUpdateCheck(settings.File())
	return err == nil && !disabled
}

func (c *Client) Check(ctx context.Context, automatic bool) (Release, error) {
	timeout := 15 * time.Second
	if automatic {
		if !c.Automatic() {
			return Release{}, nil
		}
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, err := c.get(ctx, latestURL, 2<<20)
	if err != nil {
		return Release{}, fmt.Errorf("check failed: %w", err)
	}
	var r Release
	if json.Unmarshal(data, &r) != nil || r.Draft || r.Prerelease || !version.Stable(r.Tag) {
		return Release{}, errors.New("GitHub did not return a valid stable release")
	}
	return r, nil
}

func (c *Client) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// GitHub redirects downloads to temporary signed URLs.
		return nil, errors.New("could not connect to GitHub")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || resp.ContentLength > 0 && int64(len(data)) != resp.ContentLength {
		return nil, errors.New("GitHub response incomplete or too large")
	}
	return data, nil
}

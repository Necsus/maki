package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}

func setSettings(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if content == "" {
		return
	}
	dir := filepath.Join(home, ".maki")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFrequencyAndPrivacy(t *testing.T) {
	setSettings(t, `{}`)
	calls := 0
	tr := transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.String() != latestURL || req.Body != nil || len(req.Header) != 0 {
			t.Fatal("unexpected request", req)
		}
		deadline, ok := req.Context().Deadline()
		if !ok || (calls <= 2 && time.Until(deadline) > 3*time.Second) {
			t.Fatal("missing automatic deadline")
		}
		return response(`{"tag_name":"v0.10.0","body":"notes"}`), nil
	})
	for i := 1; i <= 2; i++ {
		c := New()
		c.Current, c.http.Transport = "v0.9.0", tr
		r, err := c.Check(t.Context(), true)
		if err != nil || r.Tag != "v0.10.0" || calls != i {
			t.Fatal(r, err, calls)
		}
	}
	c := New()
	c.http.Transport = tr
	_, _ = c.Check(t.Context(), true) // dev
	setSettings(t, `{"no_update_check":true}`)
	c.Current = "v0.9.0"
	_, _ = c.Check(t.Context(), true)
	if calls != 2 {
		t.Fatal("disabled checks reached GitHub")
	}
	if _, err := c.Check(t.Context(), false); err != nil || calls != 3 {
		t.Fatal("manual check suppressed", err)
	}
	setSettings(t, `{"no_update_check":false}`)
	if _, err := c.Check(t.Context(), true); err != nil || calls != 4 {
		t.Fatal("explicit false suppressed automatic check", err)
	}
	setSettings(t, `{"no_update_check":"true"}`)
	if _, err := c.Check(t.Context(), true); err != nil || calls != 4 {
		t.Fatal("malformed settings triggered automatic check", err)
	}
}

func TestCheckFailures(t *testing.T) {
	c := New()
	for _, body := range []string{`{`, `{}`, `{"tag_name":"v2.0.0","draft":true}`, `{"tag_name":"v2.0.0","prerelease":true}`, `{"tag_name":"v2.0.0-rc.1"}`} {
		c.http.Transport = transport(func(*http.Request) (*http.Response, error) { return response(body), nil })
		if _, err := c.Check(t.Context(), false); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	c.http.Transport = transport(func(*http.Request) (*http.Response, error) {
		r := response("short")
		r.ContentLength++
		return r, nil
	})
	if _, err := c.get(t.Context(), latestURL, 32); err == nil {
		t.Fatal("incomplete response accepted")
	}
	c.http.Transport = transport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})
	if _, err := c.Check(t.Context(), false); err == nil {
		t.Fatal("network failure treated as up to date")
	}
}

func TestAutomaticDeadline(t *testing.T) {
	setSettings(t, `{}`)
	c := New()
	c.Current = "v0.1.0"
	calls := 0
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	if _, err := c.Check(t.Context(), true); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
		t.Fatal("expected timeout without retry", calls, err)
	}
}

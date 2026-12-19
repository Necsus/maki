package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleaseArchives(t *testing.T) {
	for _, system := range []string{"darwin", "windows", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			ext := ".tar.gz"
			if system == "windows" {
				ext = ".zip"
			}
			name := "maki_0.2.0_" + system + "_" + arch + ext
			if archiveName("v0.2.0", system, arch) != name {
				t.Fatal(name)
			}
		}
	}
	for _, tc := range []struct {
		system, file string
		valid        bool
	}{
		{"windows", "maki.exe", true}, {"windows", "../maki.exe", false},
		{"darwin", "maki", true}, {"linux", "/maki", false},
	} {
		var archive, out bytes.Buffer
		if tc.system == "windows" {
			z := zip.NewWriter(&archive)
			w, err := z.Create(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("new")); err != nil || z.Close() != nil {
				t.Fatal("zip fixture")
			}
		} else {
			gz := gzip.NewWriter(&archive)
			tr := tar.NewWriter(gz)
			if err := tr.WriteHeader(&tar.Header{Name: tc.file, Size: 3}); err != nil {
				t.Fatal(err)
			}
			if _, err := tr.Write([]byte("new")); err != nil || tr.Close() != nil || gz.Close() != nil {
				t.Fatal("tar fixture")
			}
		}
		err := unpack(&out, archive.Bytes(), tc.system)
		if (err == nil) != tc.valid || tc.valid && out.String() != "new" {
			t.Fatalf("%s: %v, %q", tc.file, err, out.String())
		}
		if err := unpack(&out, archive.Bytes()[:archive.Len()-4], tc.system); err == nil {
			t.Fatal("accepted truncated archive")
		}
	}
}

func TestManifestAndArchiveIntegrity(t *testing.T) {
	c := New()
	const name = "maki_0.2.0_linux_arm64.tar.gz"
	manifest := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("expected")), name)
	for _, bad := range []string{manifest + manifest, strings.ReplaceAll(manifest, "arm64", "amd64"), "bad  " + name} {
		if _, err := checksum([]byte(bad), name); err == nil {
			t.Fatal("invalid manifest accepted", bad)
		}
	}
	for _, body := range []string{"expected", "corruption"} {
		c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/"+name {
				t.Fatal(req.URL)
			}
			return response(body), nil
		})
		_, err := c.fetchArchive(t.Context(), "https://github.com/", name, []byte(manifest), func(string) {})
		if (err == nil) != (body == "expected") {
			t.Fatalf("%s: %v", body, err)
		}
	}
}

func testInstallation(t *testing.T) *Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "maki.exe")
	if err := os.WriteFile(path, []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	c := New()
	c.path, c.Current = path, "v0.1.0"
	c.initial = stat(t, path)
	return c
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := identity(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func assertBinary(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("expected %s at %s, got %q: %v", want, path, b, err)
	}
}

func TestRejectUntrustedUpdate(t *testing.T) {
	c := testInstallation(t)
	calls := 0
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if !strings.HasSuffix(req.URL.Path, "/checksums.txt") && !strings.HasSuffix(req.URL.Path, "/checksums.txt.sig") {
			t.Fatal("download attempted before authentication", req.URL)
		}
		return response("invalid"), nil
	})
	if err := c.Install(t.Context(), "v0.2.0", func(string) {}); err == nil || calls != 2 {
		t.Fatal("missing trust anchor should stop installation", calls, err)
	}
	assertBinary(t, c.path, "old")
}

func TestLockReplaceAndRollback(t *testing.T) {
	c := testInstallation(t)
	lock, err := c.lock()
	if err != nil {
		t.Fatal(err)
	}
	if other, err := c.lock(); err == nil {
		other.Close()
		t.Fatal("concurrent lock accepted")
	}
	lock.Close()
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := os.WriteFile(candidate, []byte("new"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.replace(candidate); err != nil {
		t.Fatal(err)
	}
	assertBinary(t, c.path, "new")
	assertBinary(t, c.path+".previous", "old")
	if err := c.Rollback(); err == nil {
		t.Fatal("stale session changed installation")
	}
	c.initial = stat(t, c.path)
	if err := c.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertBinary(t, c.path, "old")
	c.initial = stat(t, c.path)
	if err := c.Rollback(); err == nil {
		t.Fatal("restored more than once")
	}
}

// Use a disposable copy of the test process to exercise a mapped executable,
// including on the Windows runner. No release binary, signing key or port needed.
func TestReplaceRunningExecutable(t *testing.T) {
	if os.Getenv("MAKI_TEST_RUNNING_COPY") == "1" {
		fmt.Print("!")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	c := testInstallation(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.path, data, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.path, "-test.run=^TestReplaceRunningExecutable$")
	cmd.Env = append(os.Environ(), "MAKI_TEST_RUNNING_COPY=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	var ready [1]byte
	if _, err := io.ReadFull(stdout, ready[:]); err != nil || ready[0] != '!' {
		t.Fatal("copy did not start", err)
	}
	candidate := filepath.Join(t.TempDir(), "candidate.exe")
	if err := os.WriteFile(candidate, []byte("new"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.replace(candidate); err != nil {
		t.Fatal(err)
	}
	assertBinary(t, c.path, "new")
	if stat(t, c.path+".previous").Size() != int64(len(data)) {
		t.Fatal("backup missing")
	}
}

func TestBackupSurvivesBlockedReplacement(t *testing.T) {
	c := testInstallation(t)
	first := filepath.Join(t.TempDir(), "candidate")
	if err := os.WriteFile(first, []byte("new"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.replace(first); err != nil {
		t.Fatal(err)
	}
	c.initial = stat(t, c.path)

	t.Run("blocked", func(t *testing.T) {
		second := filepath.Join(t.TempDir(), "candidate")
		if err := os.WriteFile(second, []byte("newer"), 0700); err != nil {
			t.Fatal(err)
		}
		blockReplacement(t, c.path, second)
		if err := c.replace(second); err == nil {
			t.Fatal("expected replacement to fail before the backup changes")
		}
		assertBinary(t, c.path, "new")
		assertBinary(t, c.path+".previous", "old")
	})
	if err := c.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertBinary(t, c.path, "old")
}

func TestReplacementFailureAndDamagedBackup(t *testing.T) {
	c := testInstallation(t)
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := c.replace(candidate); err == nil {
		t.Fatal("missing replacement accepted")
	}
	assertBinary(t, c.path, "old")
	if err := os.WriteFile(candidate, []byte("new"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.replace(candidate); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.path+".previous", []byte("damaged"), 0700); err != nil {
		t.Fatal(err)
	}
	c.initial = stat(t, c.path)
	if err := c.Rollback(); err == nil {
		t.Fatal("damaged backup activated")
	}
	assertBinary(t, c.path, "new")
}

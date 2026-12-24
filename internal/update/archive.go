package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
)

// The release build pins the public certificate, never fetched alongside an update.
var certificate string

func verifySignature(manifest, signature []byte) error {
	der, err := base64.StdEncoding.DecodeString(certificate)
	if err != nil || len(der) == 0 {
		return errors.New("missing or invalid release certificate")
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return errors.New("unreadable release certificate")
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok || key.N.BitLen() < 2048 {
		return errors.New("invalid RSA public key")
	}
	digest := sha256.Sum256(manifest)
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return errors.New("invalid manifest signature")
	}
	return nil
}

func archiveName(tag, system, arch string) string {
	ext := ".tar.gz"
	if system == "windows" {
		ext = ".zip"
	}
	return "maki_" + strings.TrimPrefix(tag, "v") + "_" + system + "_" + arch + ext
}

func checksum(manifest []byte, name string) ([]byte, error) {
	var digest []byte
	for line := range strings.Lines(string(manifest)) {
		hash, file, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "  ")
		if !ok || file != name {
			continue
		}
		decoded, err := hex.DecodeString(hash)
		if digest != nil || err != nil || len(decoded) != sha256.Size {
			return nil, errors.New("ambiguous or invalid manifest entry")
		}
		digest = decoded
	}
	if digest == nil {
		return nil, fmt.Errorf("%s missing from manifest", name)
	}
	return digest, nil
}

func (c *Client) download(ctx context.Context, tag string, progress func(string)) ([]byte, error) {
	base := "https://" + repository + "/releases/download/" + tag + "/"
	progress("Verifying signature…")
	manifest, err := c.get(ctx, base+"checksums.txt", 32<<10)
	if err != nil {
		return nil, err
	}
	signature, err := c.get(ctx, base+"checksums.txt.sig", 4096)
	if err != nil {
		return nil, err
	}
	if err := verifySignature(manifest, signature); err != nil {
		return nil, err
	}
	return c.fetchArchive(ctx, base, archiveName(tag, runtime.GOOS, runtime.GOARCH), manifest, progress)
}

func (c *Client) fetchArchive(ctx context.Context, base, name string, verifiedManifest []byte, progress func(string)) ([]byte, error) {
	want, err := checksum(verifiedManifest, name)
	if err != nil {
		return nil, err
	}
	progress("Downloading " + name + "…")
	data, err := c.get(ctx, base+name, 64<<20)
	if err != nil {
		return nil, err
	}
	progress("Verifying archive…")
	digest := sha256.Sum256(data)
	if !bytes.Equal(digest[:], want) {
		return nil, errors.New("SHA-256 checksum mismatch")
	}
	return data, nil
}

const maxBinary = 128 << 20

// Extract only the expected regular file, never a path supplied by the archive.
func unpack(out io.Writer, data []byte, system string) error {
	if system == "windows" {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		if len(z.File) != 1 || z.File[0].Name != "maki.exe" || !z.File[0].Mode().IsRegular() {
			return errors.New("unexpected Windows archive")
		}
		r, err := z.File[0].Open()
		if err != nil {
			return err
		}
		defer r.Close()
		return copyBinary(out, r)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != "maki" || h.Typeflag != tar.TypeReg {
		return errors.New("unexpected tar archive")
	}
	if err := copyBinary(out, tr); err != nil {
		return err
	}
	if _, err := tr.Next(); err != io.EOF {
		return errors.New("extra content in archive")
	}
	// tar writers may pad the final block. Read through the gzip trailer, bounded.
	if n, err := io.Copy(io.Discard, io.LimitReader(gz, 1<<20)); err != nil || n == 1<<20 {
		return errors.New("invalid end of gzip archive")
	}
	return nil
}

func copyBinary(out io.Writer, in io.Reader) error {
	n, err := io.Copy(out, io.LimitReader(in, maxBinary+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxBinary {
		return errors.New("invalid binary size")
	}
	return nil
}

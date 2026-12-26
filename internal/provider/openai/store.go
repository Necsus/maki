package openai

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	service      = "github.com/necsus/maki/openai"
	maxVaultSize = 4 << 20 // 4 Mio, toutes sessions confondues
)

type profile struct {
	ClientID, Subject string
	Access, Refresh   string
	Expires           time.Time
	Scope             string
}

func (p *profile) clearTokens() {
	*p = profile{ClientID: p.ClientID, Subject: p.Subject}
}

type vault struct {
	HostID   string
	Profiles map[string]*profile
	path     string
	cipher   cipher.AEAD
}

// Les jetons peuvent dépasser la taille d’une entrée du trousseau. Seule la
// clé AES y réside. Une écriture remplace ensemble les jetons après rotation.
func openVault(dir string) (*vault, error) {
	path := filepath.Join(dir, "openai.enc")
	file, err := os.Open(path)
	first := errors.Is(err, os.ErrNotExist)
	if err != nil && !first {
		return nil, fmt.Errorf("read Maki sessions: %w", err)
	}
	if !first {
		defer file.Close()
	}
	encoded, err := keyring.Get(service, "vault-v1")
	if errors.Is(err, keyring.ErrNotFound) && first {
		key := make([]byte, 32)
		rand.Read(key)
		encoded = base64.StdEncoding.EncodeToString(key)
		err = keyring.Set(service, "vault-v1", encoded)
	}
	if err != nil {
		return nil, errors.New("Maki key unavailable in the system keychain")
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid Maki key in the system keychain")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	v := &vault{path: path, cipher: gcm}
	if first {
		v.HostID = "urn:uuid:" + hostUUID()
		v.Profiles = make(map[string]*profile)
		return v, v.save()
	}
	data, err := io.ReadAll(io.LimitReader(file, maxVaultSize+1))
	if err != nil || len(data) > maxVaultSize {
		return nil, errors.New("Maki session file unreadable or too large")
	}
	plain, err := gcm.Open(nil, nil, data, []byte(service))
	if err != nil || json.Unmarshal(plain, v) != nil || v.HostID == "" || v.Profiles == nil {
		return nil, errors.New("Maki sessions unreadable, file preserved")
	}
	return v, nil
}

func hostUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (v *vault) save() error {
	plain, err := json.Marshal(v)
	if err != nil {
		return errors.New("could not encode Maki session")
	}
	if len(plain)+v.cipher.Overhead() > maxVaultSize {
		return errors.New("Maki session file too large")
	}
	file, err := os.CreateTemp(filepath.Dir(v.path), "openai-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(v.cipher.Seal(nil, nil, plain, []byte(service)))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), v.path)
}

// Deux processus ne doivent pas échanger le même jeton de renouvellement.
func (p *Provider) withProfile(fn func(*vault, *profile) error) error {
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		return err
	}
	lock, err := lockFile(filepath.Join(p.dir, "openai.lock"))
	if err != nil {
		return fmt.Errorf("Maki session busy or lock unavailable: %w", err)
	}
	defer lock.Close()
	v, err := openVault(p.dir)
	if err != nil {
		return err
	}
	if v.Profiles[p.account] == nil {
		v.Profiles[p.account] = &profile{}
	}
	return fn(v, v.Profiles[p.account])
}

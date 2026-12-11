// Package secrets protects API keys at rest with AES-256-GCM.
//
// The 32-byte master key is resolved in this order:
//  1. the TACTLY_SECRET_KEY environment variable (any passphrase),
//  2. the operating-system keychain (desktop builds),
//  3. a key file inside the data directory, created with 0600 permissions.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	sealedPrefix   = "v1:"
	keyringService = "Tactly"
	keyringUser    = "master-key"
	keyFileName    = "secret.key"
)

// Sealer encrypts and decrypts short secrets.
type Sealer struct {
	aead   cipher.AEAD
	Source string // env, keychain or file
}

// NewSealer creates a sealer from a 32-byte key.
func NewSealer(key []byte, source string) (*Sealer, error) {
	if len(key) != 32 {
		return nil, errors.New("secrets: master key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead, Source: source}, nil
}

// Seal encrypts plaintext. Empty input yields an empty string.
func (s *Sealer) Seal(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := s.aead.Seal(nonce, nonce, []byte(plaintext), []byte("tactly"))
	return sealedPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value produced by Seal.
func (s *Sealer) Open(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, sealedPrefix) {
		return "", errors.New("secrets: unknown format")
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, sealedPrefix))
	if err != nil || len(data) < s.aead.NonceSize() {
		return "", errors.New("secrets: corrupt value")
	}
	nonce, ciphertext := data[:s.aead.NonceSize()], data[s.aead.NonceSize():]
	plaintext, err := s.aead.Open(nil, nonce, ciphertext, []byte("tactly"))
	if err != nil {
		return "", errors.New("secrets: value cannot be decrypted with the current master key")
	}
	return string(plaintext), nil
}

// Options control master-key resolution.
type Options struct {
	DataDir    string
	UseKeyring bool
	EnvValue   string
}

// Load resolves the master key and returns a sealer.
func Load(options Options) (*Sealer, error) {
	if passphrase := strings.TrimSpace(options.EnvValue); passphrase != "" {
		key := deriveKey(passphrase)
		return NewSealer(key[:], "env")
	}
	if options.UseKeyring {
		if sealer, err := fromKeyring(); err == nil {
			return sealer, nil
		}
	}
	return fromFile(filepath.Join(options.DataDir, keyFileName))
}

func deriveKey(passphrase string) [32]byte {
	return sha256.Sum256([]byte("tactly-master-key:" + passphrase))
}

func fromKeyring() (*Sealer, error) {
	encoded, err := keyring.Get(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		encoded = base64.StdEncoding.EncodeToString(key)
		if err := keyring.Set(keyringService, keyringUser, encoded); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	return NewSealer(key, "keychain")
}

func fromFile(path string) (*Sealer, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		encoded := base64.StdEncoding.EncodeToString(key)
		if err := os.WriteFile(path, []byte(encoded+"\n"), 0o600); err != nil {
			return nil, fmt.Errorf("secrets: cannot write key file: %w", err)
		}
		return NewSealer(key, "file")
	}
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, fmt.Errorf("secrets: key file is corrupt: %w", err)
	}
	return NewSealer(key, "file")
}

// Hint returns a short, non-reversible preview such as "sk-…a1b2".
func Hint(secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ""
	}
	runes := []rune(secret)
	if len(runes) <= 8 {
		return "••••"
	}
	prefix := string(runes[:3])
	return prefix + "…" + string(runes[len(runes)-4:])
}

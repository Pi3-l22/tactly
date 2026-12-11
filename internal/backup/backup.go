// Package backup reads and writes portable .tactly backup files.
//
// A backup is a small JSON envelope. When a password is set the gzip-compressed
// snapshot is encrypted with AES-256-GCM using a key derived by scrypt
// (N=2^15, r=8, p=1); the envelope header authenticates as additional data.
// Without a password the snapshot is stored as plain gzip+base64 and API keys
// are never included.
package backup

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"time"

	"golang.org/x/crypto/scrypt"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/store"
)

const (
	Format       = "tactly-backup"
	Version      = 1
	FileExt      = ".tactly"
	maxFileBytes = 256 << 20
	scryptN      = 1 << 15
	scryptR      = 8
	scryptP      = 1
	minPassword  = 8
)

// Header is the unencrypted part of a backup.
type Header struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	AppVersion string    `json:"appVersion"`
	CreatedAt  time.Time `json:"createdAt"`
	Encrypted  bool      `json:"encrypted"`
	KDF        string    `json:"kdf,omitempty"`
	N          int       `json:"n,omitempty"`
	R          int       `json:"r,omitempty"`
	P          int       `json:"p,omitempty"`
	Salt       string    `json:"salt,omitempty"`
	Nonce      string    `json:"nonce,omitempty"`
}

type envelope struct {
	Header
	Payload string `json:"payload"`
}

// Encode serialises snapshot. An empty password produces an unencrypted
// backup and strips API keys.
func Encode(snapshot store.Snapshot, password, appVersion string, now time.Time) ([]byte, error) {
	if password != "" && domain.Runes(password) < minPassword {
		return nil, apperr.Invalid("password", "the backup password must have at least 8 characters")
	}
	if password == "" {
		for i := range snapshot.Providers {
			snapshot.Providers[i].APIKey = ""
		}
	}
	plain, err := json.Marshal(snapshot)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(plain); err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	if err := writer.Close(); err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	env := envelope{Header: Header{Format: Format, Version: Version, AppVersion: appVersion, CreatedAt: now.UTC()}}
	if password == "" {
		env.Payload = base64.StdEncoding.EncodeToString(compressed.Bytes())
		return json.MarshalIndent(env, "", "  ")
	}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	if _, err := rand.Read(nonce); err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	env.Encrypted, env.KDF, env.N, env.R, env.P = true, "scrypt", scryptN, scryptR, scryptP
	env.Salt, env.Nonce = base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(nonce)
	aead, err := cipherFor(password, salt, env.N, env.R, env.P)
	if err != nil {
		return nil, err
	}
	aad, _ := json.Marshal(env.Header)
	env.Payload = base64.StdEncoding.EncodeToString(aead.Seal(nil, nonce, compressed.Bytes(), aad))
	return json.MarshalIndent(env, "", "  ")
}

// Inspect reads the header without decrypting.
func Inspect(data []byte) (Header, error) {
	env, err := parse(data)
	return env.Header, err
}

// Decode verifies and decrypts a backup.
func Decode(data []byte, password string) (store.Snapshot, Header, error) {
	env, err := parse(data)
	if err != nil {
		return store.Snapshot{}, Header{}, err
	}
	payload, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
	}
	if env.Encrypted {
		if password == "" {
			return store.Snapshot{}, env.Header, apperr.New(apperr.BackupPassword)
		}
		salt, saltErr := base64.StdEncoding.DecodeString(env.Salt)
		nonce, nonceErr := base64.StdEncoding.DecodeString(env.Nonce)
		if saltErr != nil || nonceErr != nil || env.KDF != "scrypt" || env.N < 1<<10 || env.N > 1<<20 || env.R < 1 || env.R > 32 || env.P < 1 || env.P > 16 {
			return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
		}
		aead, err := cipherFor(password, salt, env.N, env.R, env.P)
		if err != nil {
			return store.Snapshot{}, env.Header, err
		}
		if len(nonce) != aead.NonceSize() {
			return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
		}
		aad, _ := json.Marshal(env.Header)
		payload, err = aead.Open(nil, nonce, payload, aad)
		if err != nil {
			return store.Snapshot{}, env.Header, apperr.New(apperr.BackupPassword)
		}
	}
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
	}
	plain, err := io.ReadAll(io.LimitReader(reader, maxFileBytes*4))
	if err != nil {
		return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
	}
	var snapshot store.Snapshot
	if err := json.Unmarshal(plain, &snapshot); err != nil {
		return store.Snapshot{}, env.Header, apperr.New(apperr.BackupInvalid)
	}
	return snapshot, env.Header, nil
}

func parse(data []byte) (envelope, error) {
	if len(data) == 0 || len(data) > maxFileBytes {
		return envelope{}, apperr.New(apperr.BackupInvalid)
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Format != Format {
		return envelope{}, apperr.New(apperr.BackupInvalid)
	}
	if env.Version > Version {
		return envelope{}, apperr.New(apperr.BackupInvalid).WithDetail("this backup was created by a newer version of Tactly")
	}
	return env, nil
}

func cipherFor(password string, salt []byte, n, r, p int) (cipher.AEAD, error) {
	key, err := scrypt.Key([]byte(password), salt, n, r, p, 32)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	return cipher.NewGCM(block)
}

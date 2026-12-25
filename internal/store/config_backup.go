package store

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type bundle struct {
	Config      []byte
	Environment map[string]string
}

func configCipher() (cipher.AEAD, error) {
	key, e := base64.StdEncoding.DecodeString(os.Getenv("ASKBOX_BACKUP_KEY"))
	if e != nil || len(key) != 32 {
		return nil, errors.New("ASKBOX_BACKUP_KEY must contain 32 random bytes encoded in base64")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func SealConfig(yaml []byte, keys []string) ([]byte, error) {
	a, e := configCipher()
	if e != nil {
		return nil, e
	}
	b := bundle{yaml, map[string]string{}}
	for _, key := range keys {
		if !strings.HasPrefix(key, "ASKBOX_") || strings.EqualFold(key, "ASKBOX_BACKUP_KEY") {
			return nil, errors.New("invalid backup environment key")
		}
		value, ok := os.LookupEnv(key)
		if !ok {
			return nil, errors.New("missing backup environment variable")
		}
		b.Environment[key] = value
	}
	data, e := json.Marshal(b)
	if e != nil {
		return nil, e
	}
	return a.Seal(nil, nil, data, []byte("Askbox settings v1")), nil
}
func RecoverConfig(path, target string) error {
	a, e := configCipher()
	if e != nil {
		return e
	}
	blob, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	raw, e := a.Open(nil, nil, blob, []byte("Askbox settings v1"))
	if e != nil {
		return e
	}
	var b bundle
	if e = json.Unmarshal(raw, &b); e != nil {
		return e
	}
	env, e := json.MarshalIndent(b.Environment, "", "  ")
	if e != nil {
		return e
	}
	if e = os.Mkdir(target, 0700); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(target, "config.yaml"), b.Config, 0600); e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(target, "environment.json"), env, 0600)
}

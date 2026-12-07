// Package secret encrypts small values at rest with AES-256-GCM.
// The key comes from HIDEKO_SECRET_KEY; a purpose string is bound in as additional data,
// so a value sealed for one purpose cannot be opened as another.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

type Box struct{ aead cipher.AEAD }

func New(master []byte) (*Box, error) {
	if len(master) != 32 {
		return nil, errors.New("secret: key must be 32 bytes")
	}
	key, err := hkdf.Key(sha256.New, master, nil, "hidekobot tokens v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

func (b *Box) Seal(purpose string, plain []byte) []byte {
	nonce := make([]byte, b.aead.NonceSize())
	rand.Read(nonce)
	return b.aead.Seal(nonce, nonce, plain, []byte(purpose))
}

func (b *Box) Open(purpose string, sealed []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("secret: value too short")
	}
	return b.aead.Open(nil, sealed[:ns], sealed[ns:], []byte(purpose))
}

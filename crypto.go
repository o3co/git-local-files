package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const (
	magicEnc   = "GLF1" // encrypted envelope
	magicPlain = "GLF0" // plain gzipped-tar (no-encrypt)
	saltLen    = 16
	keyLen     = 32
	pbkdf2Iter = 600_000
)

// pbkdf2SHA256 implements PBKDF2 (RFC 8018) over HMAC-SHA256 using only stdlib.
func pbkdf2SHA256(password, salt []byte, iter, dkLen int) []byte {
	prf := func(key, data []byte) []byte {
		m := hmac.New(sha256.New, key)
		m.Write(data)
		return m.Sum(nil)
	}
	hLen := sha256.Size
	numBlocks := (dkLen + hLen - 1) / hLen
	dk := make([]byte, 0, numBlocks*hLen)
	idx := make([]byte, 4)
	for block := 1; block <= numBlocks; block++ {
		binary.BigEndian.PutUint32(idx, uint32(block))
		u := prf(password, append(append([]byte{}, salt...), idx...))
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			u = prf(password, u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:dkLen]
}

// sealContent wraps file content for at-rest storage. When encrypt is true it
// produces a "GLF1" AES-256-GCM envelope; otherwise a "GLF0" plain envelope.
// path binds the ciphertext to its managed path (GCM associated data) so a store
// cannot swap one file's blob for another's.
func sealContent(plain, passphrase []byte, doEncrypt bool, path string) ([]byte, error) {
	if !doEncrypt {
		return append([]byte(magicPlain), plain...), nil
	}
	return encrypt(plain, passphrase, contentAAD(path))
}

// openContent reverses sealContent. The envelope header is self-describing, so
// the read path does not depend on any configured mode. path must match the one
// used to seal (the bound associated data).
func openContent(blob, passphrase []byte, path string) ([]byte, error) {
	if len(blob) < 4 {
		return nil, errors.New("content too short")
	}
	switch string(blob[:4]) {
	case magicPlain:
		return blob[4:], nil
	case magicEnc:
		return decrypt(blob, passphrase, contentAAD(path))
	default:
		return nil, errors.New("unrecognized content header")
	}
}

// contentAAD is the GCM associated data: magic + version + the managed path.
func contentAAD(path string) []byte {
	return append([]byte(magicEnc+"\x00"), path...)
}

func encrypt(plain, passphrase, aad []byte) ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256(passphrase, salt, pbkdf2Iter, keyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, aad)
	out := append([]byte(magicEnc), salt...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

func decrypt(blob, passphrase, aad []byte) ([]byte, error) {
	if len(blob) < 4+saltLen {
		return nil, errors.New("blob too short")
	}
	if string(blob[:4]) != magicEnc {
		return nil, errors.New("not an encrypted git-local-files blob")
	}
	salt := blob[4 : 4+saltLen]
	rest := blob[4+saltLen:]
	key := pbkdf2SHA256(passphrase, salt, pbkdf2Iter, keyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(rest) < ns {
		return nil, errors.New("blob truncated")
	}
	nonce, ct := rest[:ns], rest[ns:]
	out, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, errors.New("decryption failed (wrong passphrase, wrong path, or corrupt blob)")
	}
	return out, nil
}

package main

import (
	"bytes"
	"testing"
)

func TestSealOpenRoundTripEncrypted(t *testing.T) {
	pass := []byte("hunter2")
	plain := []byte("SECRET=value\n")
	blob, err := sealContent(plain, pass, true, ".env.local")
	if err != nil {
		t.Fatal(err)
	}
	if string(blob[:4]) != magicEnc {
		t.Fatalf("encrypted blob missing GLF1 header: %q", blob[:4])
	}
	got, err := openContent(blob, pass, ".env.local")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Errorf("roundtrip mismatch: %q", got)
	}
}

func TestSealPlainPassthroughSelfDescribing(t *testing.T) {
	plain := []byte("hello world")
	blob, err := sealContent(plain, nil, false, ".env.local")
	if err != nil {
		t.Fatal(err)
	}
	if string(blob[:4]) != magicPlain {
		t.Fatalf("plain blob missing GLF0 header: %q", blob[:4])
	}
	// open without a key works — header is self-describing.
	got, err := openContent(blob, nil, ".env.local")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Errorf("plain roundtrip mismatch: %q", got)
	}
}

func TestOpenWrongKeyFails(t *testing.T) {
	blob, _ := sealContent([]byte("x"), []byte("right"), true, "f")
	if _, err := openContent(blob, []byte("wrong"), "f"); err == nil {
		t.Error("openContent accepted wrong passphrase")
	}
}

// AAD — encrypted content is bound to its file path, so a store cannot swap one
// file's blob for another's.
func TestEncryptBindsPath(t *testing.T) {
	pass := []byte("k")
	blob, err := sealContent([]byte("SECRET"), pass, true, "a/.env")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openContent(blob, pass, "b/.env"); err == nil {
		t.Error("openContent decrypted a blob under a different path (AAD not bound)")
	}
	got, err := openContent(blob, pass, "a/.env")
	if err != nil || string(got) != "SECRET" {
		t.Errorf("same-path open failed: err=%v got=%q", err, got)
	}
}

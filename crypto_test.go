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

func TestParseModeMasksSpecialBits(t *testing.T) {
	if got := parseMode("4755"); got != 0o755 {
		t.Errorf("parseMode(4755) = %o; want 0755 (setuid masked)", got)
	}
	if got := parseMode("2770"); got != 0o770 {
		t.Errorf("parseMode(2770) = %o; want 0770 (setgid masked)", got)
	}
	if got := parseMode("0600"); got != 0o600 {
		t.Errorf("parseMode(0600) = %o; want 0600", got)
	}
}

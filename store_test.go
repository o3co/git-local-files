package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveEncryptsStoreApplyDecrypts(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env.local"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	pass := []byte("pw")

	if err := saveToStore(root, "proj", repo, f, pass, true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(projectFilesDir(root, "proj"), ".env.local"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:4]) != magicEnc {
		t.Errorf("store content not encrypted, header=%q", raw[:4])
	}
	if bytes.Contains(raw, []byte("SECRET=1")) {
		t.Error("plaintext leaked into the store")
	}

	dest := t.TempDir()
	if err := applyFromStore(root, "proj", dest, f, pass, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, ".env.local"))
	if string(got) != "SECRET=1\n" {
		t.Errorf("apply mismatch: %q", got)
	}
}

func TestSavePlainStoresWithHeader(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env.local"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := saveToStore(root, "p", repo, f, nil, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(projectFilesDir(root, "p"), ".env.local"))
	if string(raw[:4]) != magicPlain {
		t.Errorf("plain store missing GLF0 header: %q", raw[:4])
	}
}

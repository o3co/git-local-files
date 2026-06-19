package main

import "testing"

// #11 — the "empty encrypt means default" rule lives in one place.
func TestEffectiveEncrypt(t *testing.T) {
	if got := effectiveEncrypt(nil); got != defaultEncrypt {
		t.Errorf("effectiveEncrypt(nil) = %q; want %q", got, defaultEncrypt)
	}
	if got := effectiveEncrypt(&Manifest{}); got != defaultEncrypt {
		t.Errorf("effectiveEncrypt(empty) = %q; want %q", got, defaultEncrypt)
	}
	if got := effectiveEncrypt(&Manifest{Encrypt: "plain"}); got != "plain" {
		t.Errorf("effectiveEncrypt(plain) = %q; want plain", got)
	}
}

// #12 — addOrUpdate distinguishes a new file from an update so add can report
// an accurate count.
func TestAddOrUpdateReportsNew(t *testing.T) {
	m := &Manifest{}
	if !m.addOrUpdate(ManagedFile{Path: "a"}) {
		t.Error("first add of a path should report new")
	}
	if m.addOrUpdate(ManagedFile{Path: "a"}) {
		t.Error("re-adding the same path should report update, not new")
	}
	if len(m.Files) != 1 {
		t.Errorf("re-add duplicated the entry: %d files", len(m.Files))
	}
}

// #13 — zero wipes a byte slice (passphrase hygiene) and tolerates nil.
func TestZero(t *testing.T) {
	b := []byte("secret")
	zero(b)
	for i, c := range b {
		if c != 0 {
			t.Fatalf("zero left byte %d = %d", i, c)
		}
	}
	zero(nil) // must not panic
}

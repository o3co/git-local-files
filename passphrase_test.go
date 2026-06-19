package main

import "testing"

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

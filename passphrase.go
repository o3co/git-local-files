package main

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

// zero wipes a byte slice (best-effort passphrase hygiene); tolerates nil.
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// passphraseFor returns the key only when the project is encrypted.
func passphraseFor(man *Manifest, confirm bool) ([]byte, error) {
	if !encryptOn(man) {
		return nil, nil
	}
	return getKey(confirm)
}

// getKey reads the passphrase from GLF_KEY, else prompts with no-echo input.
func getKey(confirm bool) ([]byte, error) {
	if v := os.Getenv("GLF_KEY"); v != "" {
		return []byte(v), nil
	}
	fmt.Fprint(os.Stderr, "passphrase: ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	if confirm {
		fmt.Fprint(os.Stderr, "confirm passphrase: ")
		pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return nil, err
		}
		if string(pw) != string(pw2) {
			return nil, fmt.Errorf("passphrases do not match")
		}
	}
	return pw, nil
}

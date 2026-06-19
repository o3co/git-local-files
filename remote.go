package main

import (
	"fmt"
	"net/url"
	"strings"
)

// parseStore resolves a --store value to a local store root.
//
//   - ""            → the local default (storeRoot()).
//   - file:///abs   → that local directory.
//   - a bare path   → used as-is.
//   - ssh:// , s3:// → recognized but not implemented yet (object backends).
//
// Object backends will serialize a project store as a cleartext manifest beside
// an encrypted content blob; until then they return a stub error so callers can
// surface a clean "not implemented" rather than silently falling back.
func parseStore(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return storeRoot(), nil
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("bad --store URL: %w", err)
	}
	switch u.Scheme {
	case "file":
		if u.Path == "" {
			return "", fmt.Errorf("file:// store needs an absolute path")
		}
		return u.Path, nil
	case "":
		return s, nil // bare local path
	case "ssh":
		return "", fmt.Errorf("ssh:// store backend not implemented yet (stub)")
	case "s3":
		return "", fmt.Errorf("s3:// store backend not implemented yet (stub)")
	default:
		return "", fmt.Errorf("unsupported store scheme %q", u.Scheme)
	}
}

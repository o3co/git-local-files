package main

import "testing"

func TestParseStoreDefaultAndFile(t *testing.T) {
	t.Setenv("GLF_HOME", "/x/store")
	if root, err := parseStore(""); err != nil || root != "/x/store" {
		t.Errorf("default store = %q, %v; want /x/store", root, err)
	}
	if root, err := parseStore("file:///abs/path"); err != nil || root != "/abs/path" {
		t.Errorf("file store = %q, %v; want /abs/path", root, err)
	}
}

func TestParseStoreObjectBackendsStub(t *testing.T) {
	for _, u := range []string{"ssh://host/path", "s3://bucket/prefix"} {
		if _, err := parseStore(u); err == nil {
			t.Errorf("parseStore(%q) should return a stub error", u)
		}
	}
}

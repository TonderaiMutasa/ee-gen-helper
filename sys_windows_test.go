//go:build windows

package main

import "testing"

// Run on Windows (or under Wine): go test -run Windows
func TestWindowsKeyStore(t *testing.T) {
	site := "https://test.example"
	key := "eeg_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := keySave(site, key); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := keyLoad(site)
	if err != nil || got != key {
		t.Fatalf("load: %q %v", got, err)
	}
	if err := keySave(site, key+"x"); err != nil { // replacing works
		t.Fatalf("resave: %v", err)
	}
	if got, _ := keyLoad(site); got != key+"x" {
		t.Fatalf("reload: %q", got)
	}
	if err := keyDelete(site); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := keyLoad(site); err == nil {
		t.Fatal("still there after delete")
	}
	t.Logf("os: %q", osVersion())
	stop := keepAwake()
	stop()
}

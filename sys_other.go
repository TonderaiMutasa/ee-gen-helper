//go:build !windows && !darwin

package main

// Linux and others: for testing the helper against a local copy of the website. The key is kept in a file that only
// this user can read; there are no windows, no start at login and no sleep control.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func keyFile(site string) string {
	return filepath.Join(dataDir(), "key-"+strings.NewReplacer(":", "_", "/", "_").Replace(site))
}
func keySave(site, key string) error {
	_ = os.MkdirAll(dataDir(), 0o700)
	return os.WriteFile(keyFile(site), []byte(key), 0o600)
}
func keyLoad(site string) (string, error) {
	b, err := os.ReadFile(keyFile(site))
	return strings.TrimSpace(string(b)), err
}
func keyDelete(site string) error                 { return os.Remove(keyFile(site)) }
func nativeAlert(title, msg string)               { fmt.Println(msg) }
func nativeChoose(title, msg, a, b string) string { fmt.Println(msg); return b }
func openURL(u string)                            {}
func hideWindow(cmd *exec.Cmd)                    {}
func keepAwake() func()                           { return func() {} }
func startAtLogin() error                         { return nil }
func stopAtLogin()                                {}
func startBackground() error                      { return nil }
func placeProblem() string                        { return "" }
func osVersion() string                           { return "" }

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// conf is kept in the helper's own folder. The key is NOT here: it is in the computer's key store
// (Windows Credential Manager, the macOS Keychain).
type conf struct {
	Site       string `json:"site"`
	Paired     bool   `json:"paired"`
	School     string `json:"school"`
	Computer   string `json:"computer"`
	ComputerID int    `json:"computerId"`
	Proxy      string `json:"proxy,omitempty"`
	Fet        string `json:"fet,omitempty"` // only if someone sets it by hand
}

func dataDir() string {
	if O.data != "" {
		return O.data
	}
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, appName)
		}
	case "darwin":
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, "Library", "Application Support", appName)
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "ee-gen-helper")
	}
	return "."
}

func confPath() string { return filepath.Join(dataDir(), "settings.json") }

func loadConf() conf {
	var c conf
	if b, err := os.ReadFile(confPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func saveConf(c conf) error {
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := confPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, confPath())
}

var logFile *os.File

func openLog() {
	_ = os.MkdirAll(dataDir(), 0o700)
	p := filepath.Join(dataDir(), "helper.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 2<<20 {
		_ = os.Rename(p, p+".old")
	}
	logFile, _ = os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func logf(f string, a ...any) {
	if logFile != nil {
		fmt.Fprintf(logFile, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(f, a...))
	}
}

// singleInstance: one background loop per user. A fixed local port is the simplest lock that works the same on
// Windows and Mac and is freed automatically if the program stops.
func singleInstance() (func(), bool) {
	l, err := net.Listen("tcp", "127.0.0.1:47613")
	if err != nil {
		return func() {}, false
	}
	return func() { l.Close() }, true
}

func osName() string {
	return runtime.GOOS + " " + runtime.GOARCH + osVersion()
}

//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const agentLabel = "org.enduringeducation.genhelper"

/* ---------- Key store: the macOS Keychain, through Apple's own security tool ---------- */

func keyAccount(site string) string { return site }

func keySave(site, key string) error {
	out, err := exec.Command("/usr/bin/security", "add-generic-password", "-U", "-s", appName, "-a", keyAccount(site), "-l", appName, "-w", key).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func keyLoad(site string) (string, error) {
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", appName, "-a", keyAccount(site), "-w").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func keyDelete(site string) error {
	return exec.Command("/usr/bin/security", "delete-generic-password", "-s", appName, "-a", keyAccount(site)).Run()
}

/* ---------- Dialogs (osascript; the text is passed as arguments, so nothing needs escaping) ---------- */

func dialog(title, msg string, buttons ...string) string {
	script := []string{"on run argv",
		"set btns to items 3 thru -1 of argv",
		"set r to display dialog (item 1 of argv) with title (item 2 of argv) buttons btns default button (count of btns) with icon note",
		"return button returned of r", "end run"}
	args := []string{}
	for _, l := range script {
		args = append(args, "-e", l)
	}
	args = append(args, msg, title)
	args = append(args, buttons...)
	out, err := exec.Command("/usr/bin/osascript", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func nativeAlert(title, msg string) { dialog(title, msg, "OK") }
func nativeChoose(title, msg, a, b string) string {
	r := dialog(title, msg, a, b)
	if r == "" {
		return a
	}
	return r
}

/* ---------- Other ---------- */

func openURL(u string) { _ = exec.Command("/usr/bin/open", u).Start() }

func hideWindow(cmd *exec.Cmd) {}

// keepAwake: Apple's caffeinate stops idle sleep while it runs. Closing the lid still sleeps a laptop.
func keepAwake() func() {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-w", fmt.Sprint(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	return func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }
}

func agentPath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Library", "LaunchAgents", agentLabel+".plist")
}

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// startAtLogin: a LaunchAgent starts "run" at login, and launchctl starts it now. It is restarted if it crashes,
// but not after it stops on purpose (disconnected).
func startAtLogin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + agentLabel + `</string>
<key>ProgramArguments</key><array><string>` + xmlEsc(exe) + `</string><string>run</string></array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ThrottleInterval</key><integer>60</integer>
<key>ProcessType</key><string>Background</string>
</dict></plist>
`
	if err := os.MkdirAll(filepath.Dir(agentPath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(agentPath(), []byte(plist), 0o644); err != nil {
		return err
	}
	dom := fmt.Sprintf("gui/%d", os.Getuid())
	_ = exec.Command("/bin/launchctl", "bootout", dom+"/"+agentLabel).Run()
	if out, err := exec.Command("/bin/launchctl", "bootstrap", dom, agentPath()).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl: %v %s", err, out)
	}
	return nil
}

func stopAtLogin() {
	_ = exec.Command("/bin/launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentLabel)).Run()
	_ = os.Remove(agentPath())
}

func startBackground() error { return nil } // launchctl bootstrap has started it

// placeProblem: a downloaded app opened from Downloads runs from a hidden, temporary place (App Translocation),
// so the LaunchAgent would point nowhere after a restart. It must be in Applications.
func placeProblem() string {
	exe, err := os.Executable()
	if err != nil || O.console {
		return ""
	}
	h, _ := os.UserHomeDir()
	if strings.Contains(exe, "/AppTranslocation/") || !(strings.HasPrefix(exe, "/Applications/") || strings.HasPrefix(exe, filepath.Join(h, "Applications")+"/")) {
		return "Please move “" + appName + "” into your Applications folder first, then open it from there.\n\n(Drag it from this window or from Downloads onto Applications in a Finder window.)"
	}
	return ""
}

func osVersion() string {
	out, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return " (macOS " + strings.TrimSpace(string(out)) + ")"
}

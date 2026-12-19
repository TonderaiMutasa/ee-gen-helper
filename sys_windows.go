//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	procCredWriteW    = advapi32.NewProc("CredWriteW")
	procCredReadW     = advapi32.NewProc("CredReadW")
	procCredDeleteW   = advapi32.NewProc("CredDeleteW")
	procCredFree      = advapi32.NewProc("CredFree")
	procMessageBoxW   = user32.NewProc("MessageBoxW")
	procSetExecState  = kernel32.NewProc("SetThreadExecutionState")
	procRtlGetVersion = ntdll.NewProc("RtlGetVersion")
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

/* ---------- Key store: Windows Credential Manager (generic credential, this user only) ---------- */

type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

const credTypeGeneric = 1
const credPersistLocalMachine = 2

func credTarget(site string) string { return appName + ": " + site }

func keySave(site, key string) error {
	target, _ := syscall.UTF16PtrFromString(credTarget(site))
	user, _ := syscall.UTF16PtrFromString("helper")
	blob := []byte(key)
	c := credential{Type: credTypeGeneric, TargetName: target, CredentialBlobSize: uint32(len(blob)), CredentialBlob: &blob[0], Persist: credPersistLocalMachine, UserName: user}
	r, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&c)), 0)
	if r == 0 {
		return err
	}
	return nil
}

func keyLoad(site string) (string, error) {
	target, _ := syscall.UTF16PtrFromString(credTarget(site))
	var pc *credential
	r, _, err := procCredReadW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&pc)))
	if r == 0 {
		return "", err
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(pc)))
	if pc.CredentialBlobSize == 0 {
		return "", errors.New("empty")
	}
	b := unsafe.Slice(pc.CredentialBlob, pc.CredentialBlobSize)
	return string(append([]byte(nil), b...)), nil
}

func keyDelete(site string) error {
	target, _ := syscall.UTF16PtrFromString(credTarget(site))
	r, _, err := procCredDeleteW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0)
	if r == 0 {
		return err
	}
	return nil
}

/* ---------- Message boxes ---------- */

const (
	mbOK        = 0x0
	mbOKCancel  = 0x1
	mbYesNo     = 0x4
	mbIconInfo  = 0x40
	mbIconQuest = 0x20
	mbSetFore   = 0x10000
	mbTopMost   = 0x40000
	idOK        = 1
	idYes       = 6
)

func msgBox(title, msg string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags|mbSetFore|mbTopMost)
	return int(r)
}

func nativeAlert(title, msg string) { msgBox(title, msg, mbOK|mbIconInfo) }

// nativeChoose: Windows message boxes have fixed buttons, so the two choices map to OK/Cancel or Yes/No.
func nativeChoose(title, msg, a, b string) string {
	switch {
	case a == "No" && b == "Yes":
		if msgBox(title, msg, mbYesNo|mbIconQuest) == idYes {
			return "Yes"
		}
		return "No"
	case a == "Cancel" && b == "OK":
		if msgBox(title, msg, mbOKCancel|mbIconInfo) == idOK {
			return "OK"
		}
		return "Cancel"
	default: // "Disconnect" / "OK": ask as a yes/no question
		if msgBox(title, msg+"\n\n"+a+" this computer?", mbYesNo|mbIconQuest) == idYes {
			return a
		}
		return b
	}
}

/* ---------- Other ---------- */

func openURL(u string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	hideWindow(cmd)
	_ = cmd.Start()
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW: no console window for fet-cl
}

// keepAwake stops Windows sleeping while FET works (SetThreadExecutionState holds only for the thread that set it).
func keepAwake() func() {
	stop := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procSetExecState.Call(0x80000000 | 0x00000001) // ES_CONTINUOUS | ES_SYSTEM_REQUIRED
		<-stop
		procSetExecState.Call(0x80000000)
	}()
	return func() { close(stop) }
}

func startAtLogin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command("reg", "add", runKey, "/v", appName, "/t", "REG_SZ", "/d", `"`+exe+`" run`, "/f")
	hideWindow(cmd)
	return cmd.Run()
}

func stopAtLogin() {
	cmd := exec.Command("reg", "delete", runKey, "/v", appName, "/f")
	hideWindow(cmd)
	_ = cmd.Run()
}

func startBackground() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "run")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func placeProblem() string { return "" }

type osVersionInfo struct {
	Size, Major, Minor, Build, Platform uint32
	CSD                                 [128]uint16
}

func osVersion() string {
	var v osVersionInfo
	v.Size = uint32(unsafe.Sizeof(v))
	if r, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v))); r != 0 {
		return ""
	}
	name := "Windows 10"
	if v.Major == 10 && v.Build >= 22000 {
		name = "Windows 11"
	} else if v.Major < 10 {
		name = "Windows (old)"
	}
	return " (" + name + " build " + itoa(int(v.Build)) + ")"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

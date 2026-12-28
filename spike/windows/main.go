//go:build windows

// Spike: does a NETCREDENTIALS_ONLY logon session get its own Credential Manager set?
package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	adv        = syscall.NewLazyDLL("advapi32.dll")
	k32        = syscall.NewLazyDLL("kernel32.dll")
	credWrite  = adv.NewProc("CredWriteW")
	credRead   = adv.NewProc("CredReadW")
	credDelete = adv.NewProc("CredDeleteW")
	withLogon  = adv.NewProc("CreateProcessWithLogonW")
	conWindow  = k32.NewProc("GetConsoleProcessList")
)

type credential struct {
	Flags, Type        uint32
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

func u(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func set(name, val string, persist uint32) string {
	b := []byte(val)
	c := credential{Type: 1, TargetName: u(name), CredentialBlobSize: uint32(len(b)), CredentialBlob: &b[0], Persist: persist, UserName: u("u")}
	if r, _, e := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 {
		return "ERR " + e.Error()
	}
	return "ok"
}

func get(name string) string {
	var p *credential
	if r, _, e := credRead.Call(uintptr(unsafe.Pointer(u(name))), 1, 0, uintptr(unsafe.Pointer(&p))); r == 0 {
		return fmt.Sprintf("none(%d)", e.(syscall.Errno))
	}
	return string(unsafe.Slice(p.CredentialBlob, p.CredentialBlobSize))
}

// spawn runs this program again in a new logon session, with inherited std handles.
func spawn(user string, args ...string) (uint32, error) {
	exe, _ := os.Executable()
	line := syscall.EscapeArg(exe)
	for _, a := range args {
		line += " " + syscall.EscapeArg(a)
	}
	var si syscall.StartupInfo
	var pi syscall.ProcessInformation
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = syscall.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = syscall.Handle(os.Stdin.Fd()), syscall.Handle(os.Stdout.Fd()), syscall.Handle(os.Stderr.Fd())
	r, _, e := withLogon.Call(uintptr(unsafe.Pointer(u(user))), uintptr(unsafe.Pointer(u("homies"))), uintptr(unsafe.Pointer(u("x"))),
		2, uintptr(unsafe.Pointer(u(exe))), uintptr(unsafe.Pointer(u(line))), 0, 0, 0,
		uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return 0, e
	}
	syscall.WaitForSingleObject(pi.Process, 20000)
	var code uint32
	syscall.GetExitCodeProcess(pi.Process, &code)
	return code, nil
}

func main() {
	if len(os.Args) > 1 {
		if session(os.Args[1:]) {
			return
		}
		switch os.Args[1] {
		case "set":
			p := uint32(2)
			if os.Args[4] == "session" {
				p = 1
			}
			fmt.Printf("  [%s] set %s: %s, reads back %s\n", os.Args[3], os.Args[2], set(os.Args[2], os.Args[3], p), get(os.Args[2]))
		case "get":
			fmt.Printf("  [%s] %s = %s\n", os.Args[3], os.Args[2], get(os.Args[2]))
		case "exit7":
			var ids [16]uint32
			n, _, _ := conWindow.Call(uintptr(unsafe.Pointer(&ids[0])), 16)
			fmt.Printf("  child stdout works; processes on its console: %d; HOMIES_ENV=%q\n", n, os.Getenv("HOMIES_ENV"))
			os.Exit(7)
		}
		return
	}
	os.Setenv("HOMIES_ENV", "inherited")
	for _, persist := range []string{"session", "machine"} {
		name := "homies-spike-" + persist
		fmt.Println(strings.ToUpper(persist))
		for _, c := range []string{"A", "B"} {
			if _, err := spawn("box"+c, "set", name, c, persist); err != nil {
				fmt.Println("  spawn failed:", err)
			}
		}
		for _, c := range []string{"A", "B"} {
			spawn("box"+c, "get", name, c)
		}
		fmt.Println("  main process sees:", get(name))
		credDelete.Call(uintptr(unsafe.Pointer(u(name))), 1, 0)
	}
	code, err := spawn("boxA", "exit7")
	fmt.Println("exit code through:", code, err)
}

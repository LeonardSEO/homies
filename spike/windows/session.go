//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	freeConsole   = k32.NewProc("FreeConsole")
	attachConsole = k32.NewProc("AttachConsole")
	crypt         = syscall.NewLazyDLL("crypt32.dll")
	protect       = crypt.NewProc("CryptProtectData")
	unprotect     = crypt.NewProc("CryptUnprotectData")
)

type blob struct {
	n uint32
	p *byte
}

func dpapi(p *syscall.LazyProc, in []byte) ([]byte, error) {
	i, o := blob{uint32(len(in)), &in[0]}, blob{}
	if r, _, e := p.Call(uintptr(unsafe.Pointer(&i)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&o))); r == 0 {
		return nil, e
	}
	return append([]byte{}, unsafe.Slice(o.p, o.n)...), nil
}

func consoleCount() uint32 {
	var ids [64]uint32
	n, _, _ := conWindow.Call(uintptr(unsafe.Pointer(&ids[0])), 64)
	return uint32(n)
}

// logon starts argv with CreateProcessWithLogonW, a hidden window and an explicit environment.
func logon(user, domain, pass string, flags uint32, env []string, argv ...string) (uint32, error) {
	var parts []string
	for _, a := range argv {
		parts = append(parts, syscall.EscapeArg(a))
	}
	var envPtr uintptr
	var block []uint16
	if env != nil {
		block = utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
		envPtr = uintptr(unsafe.Pointer(&block[0]))
	}
	var si syscall.StartupInfo
	var pi syscall.ProcessInformation
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = syscall.STARTF_USESTDHANDLES | syscall.STARTF_USESHOWWINDOW
	si.StdInput, si.StdOutput, si.StdErr = syscall.Handle(os.Stdin.Fd()), syscall.Handle(os.Stdout.Fd()), syscall.Handle(os.Stderr.Fd())
	r, _, e := withLogon.Call(uintptr(unsafe.Pointer(u(user))), uintptr(unsafe.Pointer(u(domain))), uintptr(unsafe.Pointer(u(pass))),
		uintptr(flags), uintptr(unsafe.Pointer(u(argv[0]))), uintptr(unsafe.Pointer(u(strings.Join(parts, " ")))), 0x400, envPtr, 0,
		uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return 0, e
	}
	syscall.WaitForSingleObject(pi.Process, 60000)
	var code uint32
	syscall.GetExitCodeProcess(pi.Process, &code)
	return code, nil
}

// session handles the round 2 modes and reports whether it did.
func session(args []string) bool {
	exe, _ := os.Executable()
	switch args[0] {
	case "run": // run CMD...: start CMD in a new logon session that shares this console
		argv := append([]string{exe, "inner", strconv.Itoa(os.Getpid())}, args[1:]...)
		code, err := logon("homies", "homies", "x", 2, os.Environ(), argv...)
		if err != nil {
			fmt.Println("RUN FAILED", err)
			os.Exit(78)
		}
		os.Exit(int(code))
	case "inner":
		pid, _ := strconv.Atoi(args[1])
		freeConsole.Call()
		if r, _, e := attachConsole.Call(uintptr(pid)); r == 0 {
			fmt.Println("  AttachConsole failed:", e)
		}
		c := exec.Command(args[2], args[3:]...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := c.Run(); err != nil && c.ProcessState == nil {
			fmt.Println("  inner:", err)
			os.Exit(78)
		}
		os.Exit(c.ProcessState.ExitCode())
	case "probe":
		var mode uint32
		h, err := syscall.CreateFile(u("CONOUT$"), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 3, nil, 3, 0, 0)
		tty := err == nil && syscall.GetConsoleMode(h, &mode) == nil
		fmt.Printf("  console processes=%d tty=%v env=%q credman=%s\n", consoleCount(), tty, os.Getenv("HOMIES_ENV"), set("homies-probe", "x", 2))
		file := os.Getenv("HOMIES_DPAPI")
		if old, err := os.ReadFile(file); err == nil {
			v, err := dpapi(unprotect, old)
			fmt.Printf("  dpapi from earlier session: %q %v\n", v, err)
		} else {
			enc, err := dpapi(protect, []byte("secret"))
			fmt.Println("  dpapi protect:", err, os.WriteFile(file, enc, 0o600))
		}
	case "check":
		os.Setenv("HOMIES_ENV", "inherited")
		os.Setenv("HOMIES_DPAPI", os.Args[2])
		fmt.Println("user:", os.Getenv("USERNAME"), "launcher console processes:", consoleCount())
		for i := 0; i < 2; i++ {
			out, err := exec.Command(exe, "run", exe, "probe").CombinedOutput()
			fmt.Print(string(out))
			fmt.Println("  err:", err)
		}
		err := exec.Command(exe, "run", "cmd", "/c", "exit 7").Run()
		fmt.Println("  exit code:", err)
	case "asuser": // asuser NAME PASS OUTFILE: repeat the check as a standard user
		f, _ := os.Create(args[3])
		os.Stdout, os.Stderr = f, f
		code, err := logon(args[1], ".", args[2], 1, nil, exe, "check", args[3]+".dpapi")
		fmt.Fprintln(f, "standard user exit:", code, err)
	default:
		return false
	}
	return true
}

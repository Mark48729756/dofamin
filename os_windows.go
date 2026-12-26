package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	shellName    = "PowerShell"
	createNoWind = 0x08000000
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

func background(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWind}
}

// windowed прячет чёрное окно консоли, но не окно самой программы.
func windowed(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWind} }

// inConsole открывает программу в отдельном окне консоли: там можно вводить текст.
func inConsole(dir, exe, file string) error {
	c := exec.Command("cmd.exe", "/k", exe, file)
	c.Dir, c.SysProcAttr = dir, &syscall.SysProcAttr{CreationFlags: 0x10} // CREATE_NEW_CONSOLE
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func shellCommand(s string) *exec.Cmd {
	c := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8; $OutputEncoding=[Text.Encoding]::UTF8; "+s)
	background(c)
	return c
}

func killTree(c *exec.Cmd) error {
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
	background(k)
	_ = k.Run()
	return c.Process.Kill()
}

// dieWithUs: Windows сама закроет модель, если приложение закрыли через диспетчер задач.
func dieWithUs(p *os.Process) {
	type limits struct {
		procTime, jobTime   int64
		flags               uint32
		minWS, maxWS        uintptr
		active              uint32
		affinity            uintptr
		priority, schedule  uint32
		io                  [6]uint64
		mem, jobMem, pk, jk uintptr
	}
	job, _, _ := kernel32.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return
	}
	l := limits{flags: 0x2000} // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	kernel32.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&l)), unsafe.Sizeof(l))
	h, err := syscall.OpenProcess(0x0101, false, uint32(p.Pid)) // SET_QUOTA | TERMINATE
	if err != nil {
		return
	}
	kernel32.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
	_ = syscall.CloseHandle(h)
}

// stopCopy закрывает окна Дофамина и программу, которая держит его адрес. Имя файла могло быть любым.
func stopCopy() {
	for _, w := range listWindows() {
		if w.own {
			w32(user32, "PostMessageW", w.h, 0x10, 0, 0) // WM_CLOSE
		}
	}
	if snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0); err == nil {
		e := syscall.ProcessEntry32{}
		e.Size = uint32(unsafe.Sizeof(e))
		for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
			if strings.HasPrefix(strings.ToLower(syscall.UTF16ToString(e.ExeFile[:])), "dofamin") && int(e.ProcessID) != os.Getpid() {
				if p, err := os.FindProcess(int(e.ProcessID)); err == nil {
					_ = p.Kill()
				}
			}
		}
		_ = syscall.CloseHandle(snap)
	}
	_, port, _ := net.SplitHostPort(webAddr)
	want, _ := strconv.Atoi(port)
	size := uint32(1 << 18)
	b := make([]uint32, size/4)
	table := syscall.NewLazyDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	if r, _, _ := table.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, syscall.AF_INET, 3, 0); r != 0 { // 3: кто слушает порты
		return
	}
	for i, n := 0, int(b[0]); i < n && 7+i*6 <= len(b); i++ {
		row := b[1+i*6:]
		if p := row[2]; int(p&0xff)<<8|int(p>>8&0xff) != want || int(row[5]) == os.Getpid() {
			continue
		}
		if p, err := os.FindProcess(int(row[5])); err == nil {
			_ = p.Kill()
		}
	}
}

func alert(s string) {
	t, _ := syscall.UTF16PtrFromString(s)
	h, _ := syscall.UTF16PtrFromString("Дофамин")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(h)), 0x10)
}

// openWindow открывает отдельное окно без адресной строки: Edge есть в каждой Windows 10 и 11.
func openWindow(u string) {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		for _, exe := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(os.Getenv(env), exe)
			if _, err := os.Stat(p); err != nil || os.Getenv(env) == "" {
				continue
			}
			if exec.Command(p, "--app="+u, "--user-data-dir="+filepath.Join(dataDir, "window"), "--window-size=1280,860", "--no-first-run", "--no-default-browser-check").Start() == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

func drives() []string {
	l := []string{}
	mask, _, _ := kernel32.NewProc("GetLogicalDrives").Call()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) != 0 {
			l = append(l, string(rune('A'+i))+`:\`)
		}
	}
	return l
}

func dataHome() string {
	if d, err := os.UserCacheDir(); err == nil {
		return d
	}
	return os.TempDir()
}

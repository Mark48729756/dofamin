//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

const shellName = "bash"

func background(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func windowed(c *exec.Cmd) { background(c) }

// inConsole открывает программу в терминале: там можно вводить текст.
func inConsole(dir, exe, file string) error {
	run := []string{"sh", "-c", `"$1" "$2"; printf '\nГотово, нажми Enter'; read _`, "dofamin", exe, file}
	for _, t := range [][]string{{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xfce4-terminal", "-x"}, {"xterm", "-e"}} {
		if p, err := exec.LookPath(t[0]); err == nil {
			c := exec.Command(p, append(t[1:], run...)...)
			c.Dir = dir
			background(c)
			if err := c.Start(); err != nil {
				return err
			}
			go func() { _ = c.Wait() }()
			return nil
		}
	}
	return errors.New("не нашёл терминал")
}

func shellCommand(s string) *exec.Cmd {
	c := exec.Command("bash", "-c", s)
	background(c)
	return c
}

func killTree(c *exec.Cmd) error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }

// dieWithUs: маленький сторож закроет модель, если приложение сняли принудительно.
func dieWithUs(p *os.Process) {
	c := exec.Command("sh", "-c", `while kill -0 "$1" 2>/dev/null && kill -0 "$2" 2>/dev/null; do sleep 1; done; kill -0 "$1" 2>/dev/null || kill "$2" 2>/dev/null`,
		"dofamin-guard", strconv.Itoa(os.Getpid()), strconv.Itoa(p.Pid))
	background(c)
	if c.Start() == nil {
		go func() { _ = c.Wait() }()
	}
}

const mac = runtime.GOOS == "darwin"

// opener открывает файлы и ссылки тем, чем их открывает система.
func opener() string {
	if mac {
		return "open"
	}
	return "xdg-open"
}

// macSay показывает текст средствами macOS; сам текст идёт отдельным параметром, а не внутри скрипта.
func macSay(how, s string) *exec.Cmd {
	return exec.Command("osascript", "-e", "on run a", "-e", how, "-e", "end run", s)
}

func alert(s string) {
	fmt.Fprintln(os.Stderr, s)
	if mac {
		_ = macSay(`display alert "Дофамин" message (item 1 of a)`, s).Run()
		return
	}
	for _, a := range [][]string{{"zenity", "--error", "--no-markup", "--title=Дофамин", "--text=" + s}, {"kdialog", "--title", "Дофамин", "--error", s}, {"notify-send", "Дофамин", s}} {
		if _, err := exec.LookPath(a[0]); err == nil && exec.Command(a[0], a[1:]...).Run() == nil {
			return
		}
	}
}

// openWindow: отдельное окно умеют браузеры на основе Chromium, в остальных откроется вкладка.
func openWindow(u string) {
	start := func(name string, args ...string) bool {
		c := exec.Command(name, args...)
		background(c)
		if c.Start() != nil {
			return false
		}
		go func() { _ = c.Wait() }()
		return true
	}
	if mac {
		h, _ := os.UserHomeDir()
		for _, b := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium", "Vivaldi"} {
			for _, d := range []string{"/Applications", filepath.Join(h, "Applications")} {
				if start(filepath.Join(d, b+".app", "Contents", "MacOS", b), "--app="+u, "--user-data-dir="+filepath.Join(dataDir, "window"), "--window-size=1280,860", "--no-first-run", "--no-default-browser-check") {
					return
				}
			}
		}
	}
	for _, b := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "brave", "vivaldi", "vivaldi-stable"} {
		p, err := exec.LookPath(b)
		if err != nil {
			continue
		}
		args := []string{"--app=" + u, "--window-size=1280,860", "--no-first-run", "--no-default-browser-check"}
		if real, err := filepath.EvalSymlinks(p); err == nil && !strings.Contains(real, "snap") && !isSnapScript(p) { // snap не пускает в чужие папки
			args = append(args, "--user-data-dir="+filepath.Join(dataDir, "window"))
		}
		if start(p, args...) {
			return
		}
	}
	for _, id := range []string{"com.google.Chrome", "org.chromium.Chromium", "com.microsoft.Edge", "com.brave.Browser"} {
		if exec.Command("flatpak", "info", id).Run() == nil && start("flatpak", "run", id, "--app="+u) {
			return
		}
	}
	if !start(opener(), u) {
		alert("Не нашёл браузер. Открой в нём адрес " + u)
	}
}

// chromium-browser в Ubuntu это скрипт, который запускает snap.
func isSnapScript(p string) bool {
	b, err := os.ReadFile(p)
	return err == nil && len(b) < 100000 && strings.Contains(string(b), "/snap/")
}

// stopCopy просит закрыться другие копии приложения этого же пользователя.
func stopCopy() {
	out, _ := exec.Command("ps", "-U", strconv.Itoa(os.Getuid()), "-o", "pid=,comm=").Output()
	for _, ln := range strings.Split(string(out), "\n") {
		pid, name, _ := strings.Cut(strings.TrimSpace(ln), " ")
		if n, err := strconv.Atoi(pid); err == nil && n != os.Getpid() && strings.HasPrefix(filepath.Base(strings.TrimSpace(name)), "dofamin") {
			_ = syscall.Kill(n, syscall.SIGTERM)
		}
	}
}

// drives показывает подключённые диски, в том числе раздел Windows.
func drives() []string {
	l := []string{}
	for _, m := range []string{"/media/*/*", "/run/media/*/*", "/mnt/*", "/Volumes/*"} {
		ps, _ := filepath.Glob(m)
		for _, p := range ps {
			if es, err := os.ReadDir(p); err == nil && len(es) > 0 {
				l = append(l, p)
			}
		}
	}
	return l
}

func dataHome() string {
	if h, err := os.UserHomeDir(); err == nil && mac {
		return filepath.Join(h, "Library", "Application Support")
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "share")
	}
	return os.TempDir()
}

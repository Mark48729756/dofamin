//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var openDesk = func(ctx context.Context) (Desk, error) {
	if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		return openPortal(ctx)
	}
	if os.Getenv("DISPLAY") == "" {
		return nil, errors.New("не вижу экрана: нет ни X11, ни Wayland")
	}
	return openX11()
}

func init() {
	if mac { // управлять экраном macOS мы пока не умеем, окно само спрячет эту кнопку
		openDesk = nil
	}
}

const windowClass = "127.0.0.1__app.html" // так Chrome и его родня называют окно --app

func openPath(p string) { startQuiet(opener(), p) }

func notify(s string) {
	if mac {
		_ = macSay(`display notification (item 1 of a) with title "Дофамин"`, s).Start()
		return
	}
	startQuiet("notify-send", "-a", "Дофамин", "-i", "dofamin", "Дофамин", s)
}

func startQuiet(name string, args ...string) bool {
	c := exec.Command(name, args...)
	background(c)
	if c.Start() != nil {
		return false
	}
	go func() { _ = c.Wait() }()
	return true
}

type desktopApp struct {
	id, exec, show string
	names          []string
	terminal       bool
}

func dataDirs() []string {
	l := []string{dataHome()}
	d := os.Getenv("XDG_DATA_DIRS")
	if d == "" {
		d = "/usr/local/share:/usr/share"
	}
	l = append(l, filepath.SplitList(d)...)
	h, _ := os.UserHomeDir()
	return append(l, "/var/lib/flatpak/exports/share", filepath.Join(h, ".local/share/flatpak/exports/share"), "/var/lib/snapd/desktop")
}

func desktopApps() (l []desktopApp) {
	seen := map[string]bool{}
	for _, d := range dataDirs() {
		_ = filepath.WalkDir(filepath.Join(d, "applications"), func(p string, e os.DirEntry, err error) error {
			id, ok := strings.CutSuffix(filepath.Base(p), ".desktop")
			if err != nil || e.IsDir() || !ok || seen[id] {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			seen[id] = true
			a := desktopApp{id: id, names: []string{id}}
			hidden, main := false, false
			for _, ln := range strings.Split(string(b), "\n") {
				if ln = strings.TrimSpace(ln); strings.HasPrefix(ln, "[") {
					main = ln == "[Desktop Entry]"
					continue
				}
				k, v, _ := strings.Cut(ln, "=")
				k, v = strings.TrimSpace(k), strings.TrimSpace(v)
				if !main {
					continue
				}
				switch k {
				case "Name", "Name[ru]", "GenericName", "GenericName[ru]":
					if a.names = append(a.names, v); a.show == "" || k == "Name[ru]" {
						a.show = v
					}
				case "Exec":
					a.exec = v
				case "Terminal":
					a.terminal = v == "true"
				case "Hidden", "NoDisplay":
					hidden = hidden || v == "true"
				}
			}
			if a.exec != "" && !hidden && id != "dofamin" {
				l = append(l, a)
			}
			return nil
		})
	}
	return
}

func openApp(name string) (string, error) {
	name = strings.TrimSpace(name)
	var best *desktopApp
	score := 0
	apps := desktopApps()
	for i := range apps {
		if p := matchApp(name, apps[i].names); p > score {
			best, score = &apps[i], p
		}
	}
	if score < 100 && webLink.MatchString(name) {
		if name = fullLink(name); !startQuiet("xdg-open", name) {
			return "", errors.New("не нашёл, чем открыть сайт")
		}
		return "Открываю сайт " + name + ". Вот экран.", nil
	}
	if best == nil {
		var l []string
		for _, a := range apps {
			l = append(l, a.show)
		}
		sort.Strings(l)
		return "", errors.New("нет такой программы. Есть: " + clip(strings.Join(l, ", "), 1500))
	}
	args := splitExec(best.exec)
	if len(args) == 0 {
		return "", errors.New("у этой программы нет команды запуска")
	}
	if best.terminal {
		for _, t := range [][]string{{"konsole", "-e"}, {"gnome-terminal", "--"}, {"xfce4-terminal", "-x"}, {"x-terminal-emulator", "-e"}, {"xterm", "-e"}} {
			if _, err := exec.LookPath(t[0]); err == nil {
				args = append(append([]string{}, t...), args...)
				break
			}
		}
	}
	if !startQuiet(args[0], args[1:]...) {
		return "", errors.New("не получилось запустить " + best.show)
	}
	return "Открываю: " + best.show + ". Вот экран.", nil
}

// splitExec разбирает строку Exec из ярлыка: кавычки, экранирование и места для файлов вроде %U.
func splitExec(s string) (l []string) {
	var cur strings.Builder
	quoted, has := false, false
	flush := func() {
		if has {
			l = append(l, cur.String())
		}
		cur.Reset()
		has = false
	}
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		switch c := r[i]; {
		case c == '"':
			quoted, has = !quoted, true
		case c == '\\' && i+1 < len(r):
			i++
			cur.WriteRune(r[i])
			has = true
		case c == '%' && i+1 < len(r):
			if i++; r[i] == '%' {
				cur.WriteRune('%')
				has = true
			}
		case (c == ' ' || c == '\t') && !quoted:
			flush()
		default:
			cur.WriteRune(c)
			has = true
		}
	}
	flush()
	return
}

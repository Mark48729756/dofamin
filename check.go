package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Проверка написанного: приложение само запускает код и отдаёт модели ошибку, пока не заработает.

const maxFixes = 5

var (
	// такое без человека не запускаем: сеть, другие программы, ввод с клавиатуры
	noRunRe  = regexp.MustCompile(`(?m)^\s*(?:import|from)\s+(?:requests|httpx|aiohttp|urllib|socket|smtplib|ftplib|paramiko|telebot|telegram|aiogram|discord|vk_api|subprocess|ctypes|winreg|pyautogui|pynput|keyboard|selenium|playwright)\b|os\.(?:system|popen|startfile|remove|rename)|open\([^)]*["'][wax]`)
	inputRe  = regexp.MustCompile(`\binput\s*\(`)
	moduleRe = regexp.MustCompile(`No module named ['"]([\w.]+)`)
	pipName  = map[string]string{"pygame": "pygame-ce", "cv2": "opencv-python", "PIL": "pillow", "sklearn": "scikit-learn", "bs4": "beautifulsoup4", "yaml": "pyyaml"}
)

func python() string {
	for _, n := range []string{"python3", "python", "py"} {
		p, err := exec.LookPath(n)
		if err != nil || strings.Contains(p, "WindowsApps") { // там заглушка, которая открывает магазин
			continue
		}
		return p
	}
	return ""
}

// probe запускает программу на несколько секунд без окна. Если за это время не упала, считаем, что работает.
func probe(ctx context.Context, dir string, limit time.Duration, exe string, args ...string) (out string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c := exec.Command(exe, args...)
	background(c)
	var o tail
	c.Dir, c.Stdout, c.Stderr, c.WaitDelay = dir, &o, &o, 2*time.Second
	c.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy", "PYGAME_HIDE_SUPPORT_PROMPT=1", "PYTHONIOENCODING=utf-8", "PYTHONDONTWRITEBYTECODE=1", "MPLBACKEND=Agg")
	if err := c.Start(); err != nil {
		return "", true // нечем проверить, это не ошибка кода
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = killTree(c)
		<-done
		return "", true
	}
	return clip(strings.TrimSpace(clean(strings.ToValidUTF8(string(o.head)+string(o.end), "?"))), 1500), err == nil
}

// tryFile проверяет один файл. need: каких пакетов не хватает на этом компьютере.
func (s *Session) tryFile(ctx context.Context, p string) (problem, need string, ran bool) {
	t, err := readText(p)
	if err != nil {
		return "", "", false
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".py":
		py := python()
		if py == "" {
			return "", "", false
		}
		if out, ok := probe(ctx, s.Dir, 8*time.Second, py, "-c", "import ast,sys;ast.parse(open(sys.argv[1],encoding='utf-8-sig').read(),sys.argv[1])", p); !ok {
			return out, "", true
		}
		m := modeOf(s.mode())
		if why, _ := s.why("python " + filepath.Base(p)); m != "auto" && m != "full" || why != "" || s.fromWeb() || noRunRe.MatchString(t) || inputRe.MatchString(t) {
			return "", "", true
		}
		out, ok := probe(ctx, filepath.Dir(p), 6*time.Second, py, p)
		if x := moduleRe.FindStringSubmatch(out); !ok && x != nil {
			n := strings.Split(x[1], ".")[0]
			if _, err := os.Stat(filepath.Join(filepath.Dir(p), n+".py")); err != nil {
				if v := pipName[n]; v != "" {
					n = v
				}
				return "", n, true
			}
		}
		if !ok && strings.Contains(out, "Traceback") {
			return out, "", true
		}
		return "", "", true
	case ".js", ".mjs":
		if node, err := exec.LookPath("node"); err == nil {
			out, ok := probe(ctx, s.Dir, 8*time.Second, node, "--check", p)
			if !ok {
				return out, "", true
			}
			return "", "", true
		}
	}
	return "", "", false
}

// written: какие файлы модель меняла после записи from.
func (s *Session) written(from int) (l []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, it := range s.Items[min(from, len(s.Items)):] {
		if strings.HasSuffix(it.Tool, "_file") && it.Tool != "read_file" && it.State == "done" && !seen[it.Arg] {
			seen[it.Arg] = true
			l = append(l, it.Arg)
		}
	}
	return
}

// check запускает всё, что изменилось; возвращает текст ошибки для модели или пустую строку.
func (s *Session) check(ctx context.Context, from int) string {
	for _, f := range s.written(from) {
		p, err := s.resolve(f)
		if err != nil || !s.inside(p) || ctx.Err() != nil {
			continue
		}
		bad, need, ran := s.tryFile(ctx, p)
		if !ran || ctx.Err() != nil {
			continue
		}
		it := &Item{Kind: "tool", Tool: "check", Arg: f, State: "done"}
		if need != "" {
			it.State, it.Out = "error", "На этом компьютере нет пакета. Поставь его командой:\npython -m pip install "+need
		} else if bad != "" {
			it.State, it.Out = "error", bad
		}
		s.push(it)
		if bad != "" {
			return "Приложение запустило " + f + ", и он упал:\n" + bad + "\n\nНайди причину и исправь её через edit_file. Если не уверен, сначала прочитай файл."
		}
	}
	return ""
}

// launch запускает программу из проекта с настоящим окном: человек сам нажал «Запустить».
func (s *Session) launch(f string) error {
	p, err := s.resolve(f)
	if err != nil || !s.inside(p) || strings.ToLower(filepath.Ext(p)) != ".py" {
		return errors.New("Запустить можно файл .py из проекта")
	}
	if _, err := os.Stat(p); err != nil {
		return errors.New("Файла уже нет")
	}
	py := python()
	if py == "" {
		return errors.New("Не нашёл Python. Поставь его с python.org и отметь «Add to PATH»")
	}
	if t, err := readText(p); err == nil && inputRe.MatchString(t) { // ждёт ввод, нужна настоящая консоль
		if err := inConsole(filepath.Dir(p), py, p); err != nil {
			return errors.New("Не получилось открыть консоль: " + err.Error())
		}
		return nil
	}
	s.mu.Lock()
	if s.live != nil {
		s.mu.Unlock()
		return errors.New("Программа уже запущена. Закрой её окно и попробуй снова")
	}
	c := exec.Command(py, p)
	windowed(c)
	var o tail
	c.Dir, c.Stdout, c.Stderr, c.WaitDelay = filepath.Dir(p), &o, &o, 2*time.Second
	c.Env = append(os.Environ(), "PYGAME_HIDE_SUPPORT_PROMPT=1", "PYTHONIOENCODING=utf-8")
	if err := c.Start(); err != nil {
		s.mu.Unlock()
		return errors.New("Не запустилось: " + err.Error())
	}
	s.live = c
	s.mu.Unlock()
	go func() {
		err := c.Wait()
		s.mu.Lock()
		s.live = nil
		s.mu.Unlock()
		out := clip(strings.TrimSpace(clean(strings.ToValidUTF8(string(o.head)+string(o.end), "?"))), 2500)
		it := &Item{Kind: "tool", Tool: "check", Arg: s.show(p), State: "done", Out: out}
		if x := moduleRe.FindStringSubmatch(out); err != nil && x != nil {
			n := strings.Split(x[1], ".")[0]
			if v := pipName[n]; v != "" {
				n = v
			}
			it.Out = "На этом компьютере нет пакета. Поставь его командой:\npython -m pip install " + n
		}
		if err != nil {
			it.State = "error"
		}
		if err == nil && out == "" {
			return // окно просто закрыли
		}
		s.push(it)
		s.mu.Lock()
		if err != nil {
			s.Notes = append(s.Notes, "Человек запустил "+s.show(p)+", и вышла ошибка: "+one(out, 700))
		}
		s.save()
		s.mu.Unlock()
	}()
	return nil
}

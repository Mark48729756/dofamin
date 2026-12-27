package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

func spec(name, about string, required []string, props map[string]string) map[string]any {
	ps := map[string]any{}
	for k, v := range props {
		t := "string"
		if k == "from" {
			t = "integer"
		}
		ps[k] = map[string]string{"type": t, "description": v}
	}
	return map[string]any{"type": "function", "function": map[string]any{"name": name, "description": about,
		"parameters": map[string]any{"type": "object", "properties": ps, "required": required}}}
}

var toolSpecs = []any{
	spec("list_files", "Показать файлы и папки", nil, map[string]string{"path": "Папка, по умолчанию папка проекта"}),
	spec("read_file", "Прочитать текстовый файл, до 300 строк за раз", []string{"path"}, map[string]string{"path": "Путь к файлу", "from": "С какой строки, начиная с 1"}),
	spec("search", "Найти текст (регулярное выражение) в файлах проекта", []string{"pattern"}, map[string]string{"pattern": "Что искать", "path": "Где искать, по умолчанию весь проект"}),
	spec("edit_file", "Заменить кусок файла. old должен встречаться в файле ровно один раз", []string{"path", "old", "new"}, map[string]string{"path": "Путь к файлу", "old": "Точный старый текст с отступами", "new": "Новый текст"}),
	spec("write_file", "Создать файл или полностью заменить его содержимое", []string{"path", "content"}, map[string]string{"path": "Путь к файлу", "content": "Весь текст файла"}),
	spec("append_file", "Дописать текст в конец файла. Для больших файлов: начало через write_file, остальное частями сюда", []string{"path", "content"}, map[string]string{"path": "Путь к файлу", "content": "Продолжение, без повтора того, что уже есть"}),
	spec("run", "Выполнить команду в папке проекта через "+shellName+". Не для программ, которые ждут ввода или работают бесконечно", []string{"command"}, map[string]string{"command": "Команда"}),
}

var webSpec = spec("web_search", "Найти в интернете: свежие данные, документация, ошибки, незнакомые библиотеки", []string{"query"}, map[string]string{"query": "Короткий поисковый запрос"})

const readOnly = 3 // первые три инструмента ничего не меняют

var skipDirs = map[string]bool{".git": true, "node_modules": true, "__pycache__": true, ".venv": true, "venv": true, "dist": true, "build": true}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n*2/3]) + fmt.Sprintf("\n… вырезано %d символов …\n", len(r)-n) + string(r[len(r)-n/3:])
}

func one(s string, n int) string {
	s = clean(strings.ReplaceAll(s, "\n", " ⏎ "))
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// resolve возвращает настоящий путь (после ссылок), даже если файла ещё нет.
func (s *Session) resolve(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return s.Dir, nil
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.Dir, s.trimBase(p))
	}
	p = filepath.Clean(p)
	rest := ""
	for cur := p; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), nil
		}
		if _, err := os.Lstat(cur); err == nil {
			return "", errors.New("битая ссылка: " + cur)
		}
		up := filepath.Dir(cur)
		if up == cur {
			return "", errors.New("нет такого пути: " + p)
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = up
	}
}

// trimBase: модель иногда пишет «проект/main.py», хотя уже находится в папке «проект». Лишнее имя убираем.
func (s *Session) trimBase(p string) string {
	base := filepath.Base(s.Dir)
	head, rest, ok := strings.Cut(filepath.ToSlash(filepath.Clean(p)), "/")
	if head != base {
		return p
	}
	if _, err := os.Lstat(filepath.Join(s.Dir, base)); err == nil { // такая папка внутри правда есть
		return p
	}
	if !ok {
		return "."
	}
	return filepath.FromSlash(rest)
}

func (s *Session) inside(p string) bool {
	rel, err := filepath.Rel(s.Dir, p)
	return err == nil && filepath.IsLocal(rel)
}

func (s *Session) show(p string) string {
	if s.inside(p) {
		p, _ = filepath.Rel(s.Dir, p)
	}
	return one(p, 200)
}

const refused = "Пользователь отказал. Не делай это в обход, спроси, как поступить."

// diff показывает изменённую середину и пару строк вокруг.
func diff(old, new string) (l []DiffLine, add, del int) {
	split := func(x string) []string {
		if x = strings.TrimSuffix(strings.ReplaceAll(x, "\r\n", "\n"), "\n"); x == "" {
			return nil
		}
		return strings.Split(x, "\n")
	}
	a, b := split(old), split(new)
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	q := 0
	for q < len(a)-p && q < len(b)-p && a[len(a)-1-q] == b[len(b)-1-q] {
		q++
	}
	put := func(sign string, ls []string) {
		for _, x := range ls {
			if len(l) < 600 {
				l = append(l, DiffLine{sign, one(x, 400)})
			}
		}
	}
	put(" ", a[max(0, p-3):p])
	put("-", a[p:len(a)-q])
	put("+", b[p:len(b)-q])
	put(" ", a[len(a)-q:min(len(a), len(a)-q+3)])
	return l, len(b) - q - p, len(a) - q - p
}

func (s *Session) do(ctx context.Context, c Call) string {
	name := c.Function.Name
	i := s.push(&Item{Kind: "tool", Tool: name, State: "run"})
	fail := func(msg string) string {
		s.change(i, func(it *Item) { it.State, it.Out = "error", msg })
		return "Ошибка: " + msg
	}
	var g struct {
		Path, Pattern, Old, New, Content, Command, Query string
		From                                             json.Number
		Broken                                           *string `json:"_broken"`
	}
	if err := json.Unmarshal([]byte(c.Function.Arguments), &g); err != nil || g.Broken != nil {
		return fail("аргументы не читаются, повтори вызов с правильным JSON")
	}
	if name == "web_search" {
		if strings.TrimSpace(g.Query) == "" {
			return fail("пустой запрос")
		}
		if getPrefs().NoWeb {
			return fail("поиск в интернете выключен")
		}
		out, err := s.surf(ctx, i, one(g.Query, 300))
		if err != nil {
			return "Ошибка: " + err.Error()
		}
		return out
	}
	if s.Dir == "" {
		return fail("папка проекта не открыта")
	}
	if name == "run" || name == "edit_file" || name == "write_file" || name == "append_file" {
		if s.mode() == "plan" {
			return fail("сейчас режим плана: менять файлы и запускать команды нельзя")
		}
	}
	if name == "run" {
		if strings.TrimSpace(g.Command) == "" {
			return fail("пустая команда")
		}
		s.change(i, func(it *Item) { it.Arg = clean(g.Command) }) // целиком: человек разрешает то, что видит
		why, need := s.needAsk(g.Command)
		s.change(i, func(it *Item) { it.Why = why })
		if need && !s.ask(ctx, i, false) {
			return refused
		}
		out, ok := runCommand(ctx, s.Dir, g.Command)
		s.change(i, func(it *Item) {
			it.Out = out
			if it.State = "done"; !ok {
				it.State = "error"
			}
		})
		if out == "" {
			return "Выполнено, вывода нет"
		}
		if base := filepath.Base(s.Dir); strings.Contains(out, "No module named '"+base) {
			out += "\nТы уже внутри папки " + base + ", поэтому импортируй без её имени: не «from " + base + ".cart import Cart», а «from cart import Cart». Программы запускай так: python main.py"
		}
		return out
	}
	p, err := s.resolve(g.Path)
	if err != nil {
		return fail(err.Error())
	}
	in := s.inside(p)
	s.change(i, func(it *Item) {
		if it.Arg, it.Outer = s.show(p), !in; name == "search" {
			it.Arg = one(g.Pattern, 200)
			if !in {
				it.Arg += " в " + s.show(p)
			}
		}
	})
	var out string
	switch name {
	case "list_files", "read_file", "search":
		if !in && modeOf(s.mode()) != "full" && !s.ask(ctx, i, false) { // чтение вне проекта тоже только с разрешения
			return refused
		}
		switch name {
		case "list_files":
			out, err = listFiles(p)
		case "read_file":
			from, _ := g.From.Int64()
			out, err = readFile(p, int(from))
		default:
			out, err = s.search(ctx, p, g.Pattern)
		}
	case "edit_file", "write_file", "append_file":
		var old, next string
		exists := true
		if name == "edit_file" {
			old, next, err = edited(p, g.Old, g.New)
		} else if old, err = readText(p); err != nil {
			if _, e := os.Lstat(p); e == nil {
				return fail(err.Error()) // папка, двоичный или слишком большой файл
			}
			exists, err = false, nil
		}
		if err != nil {
			return fail(err.Error())
		}
		if name == "write_file" {
			next = g.Content
		} else if name == "append_file" {
			if next = old; next != "" && !strings.HasSuffix(next, "\n") {
				next += "\n"
			}
			next += g.Content
		}
		if name == "edit_file" && next != old {
			s.mu.Lock()
			delete(s.lost, p)
			s.mu.Unlock()
		}
		if exists && next == old && name == "edit_file" {
			s.mu.Lock()
			if s.lost == nil {
				s.lost = map[string]string{}
			}
			s.lost[p] = g.Old
			s.mu.Unlock()
		}
		if exists && next == old { // «правка», после которой всё как было: модель считает, что починила
			return fail("файл не изменился, новый текст такой же, как старый. Посмотри на ошибку ещё раз: что именно должно стать другим?")
		}
		s.change(i, func(it *Item) { it.Diff, it.Add, it.Del = diff(old, next) })
		if m := modeOf(s.mode()); m != "full" && !(in && m == "auto") && !s.ask(ctx, i, in) {
			return refused
		}
		if err = save(p, next, old, exists); err != nil {
			return fail(err.Error())
		}
		s.change(i, func(it *Item) { it.State = "done" })
		s.keepUndo(i, Undo{p, old, next, exists})
		return fmt.Sprintf("Готово, в файле строк: %d", strings.Count(strings.TrimRight(next, "\n"), "\n")+1) + outline(next) + pyNote(p, next) + s.again(p, old, next)
	default:
		return fail("нет инструмента " + name)
	}
	if err != nil {
		return fail(err.Error())
	}
	s.change(i, func(it *Item) { it.State, it.Out = "done", clip(out, 4000) })
	return out
}

var defRe = regexp.MustCompile(`(?m)^[ \t]*(?:export |async |public |static )*(?:class|def|func|function|fn|interface|struct) +\(?[\w$][\w$ *]*\)? ?[\w$]*`)

// outline: что уже есть в большом файле, чтобы модель не писала одно и то же дважды.
func outline(t string) string {
	if strings.Count(t, "\n") < 80 {
		return ""
	}
	var l []string
	seen := map[string]bool{}
	for _, m := range defRe.FindAllString(t, -1) {
		if m = strings.TrimSpace(m); !seen[m] {
			seen[m] = true
			l = append(l, m)
		}
	}
	if len(l) == 0 {
		return ""
	}
	return ". Уже есть: " + clip(strings.Join(l, ", "), 1500)
}

func listFiles(dir string) (string, error) {
	var b strings.Builder
	n := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if n++; n > 200 {
			b.WriteString("… показаны первые 200\n")
			return filepath.SkipAll
		}
		if d.IsDir() {
			b.WriteString(filepath.ToSlash(rel) + "/\n")
			if skipDirs[d.Name()] || strings.Count(rel, string(filepath.Separator)) >= 2 {
				return filepath.SkipDir
			}
			return nil
		}
		b.WriteString(filepath.ToSlash(rel) + "\n")
		return nil
	})
	if err == nil && b.Len() == 0 {
		return "(папка пустая)", nil
	}
	return b.String(), err
}

func readText(p string) (string, error) {
	st, err := os.Stat(p)
	if err != nil {
		return "", errors.New("нет такого файла")
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("это не обычный файл")
	}
	if st.Size() > 2<<20 {
		return "", errors.New("файл больше 2 МБ")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return "", errors.New("это не текст в UTF-8")
	}
	return string(b), nil
}

func readFile(p string, from int) (string, error) {
	s, err := readText(p)
	if err != nil {
		return "", err
	}
	ls := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	from = max(from, 1)
	if from > len(ls) {
		return "", fmt.Errorf("в файле всего %d строк", len(ls))
	}
	to := min(from+299, len(ls))
	out := clip(strings.Join(ls[from-1:to], "\n"), 12000)
	if from > 1 || to < len(ls) {
		out += fmt.Sprintf("\n(строки %d-%d из %d)", from, to, len(ls))
	}
	if out == "" {
		out = "(файл пустой)"
	}
	return out, nil
}

func (s *Session) search(ctx context.Context, dir, pattern string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = regexp.MustCompile(regexp.QuoteMeta(pattern))
	}
	var b strings.Builder
	n := 0
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] && p != dir {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		text, err := readText(p)
		if err != nil {
			return nil
		}
		for i, l := range strings.Split(text, "\n") {
			if re.MatchString(l) {
				fmt.Fprintf(&b, "%s:%d: %s\n", filepath.ToSlash(s.show(p)), i+1, one(strings.TrimSpace(l), 200))
				if n++; n == 60 {
					b.WriteString("… показаны первые 60\n")
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if err == nil && n == 0 {
		return "Ничего не найдено", nil
	}
	return b.String(), err
}

// edited возвращает текст файла до и после замены.
func edited(p, old, new string) (was, next string, err error) {
	if was, err = readText(p); err != nil {
		return
	}
	if old == "" {
		return "", "", errors.New("old пустой; для нового файла есть write_file")
	}
	if strings.Contains(was, "\r\n") { // сохраняем переносы Windows
		crlf := func(x string) string { return strings.ReplaceAll(strings.ReplaceAll(x, "\r\n", "\n"), "\n", "\r\n") }
		old, new = crlf(old), crlf(new)
	}
	if n := strings.Count(was, old); n != 1 {
		return "", "", fmt.Errorf("старый текст найден %d раз, а нужно ровно 1; прочитай файл и возьми точный кусок", n)
	}
	return was, strings.Replace(was, old, new, 1), nil
}

// save пишет файл, если его не изменили, пока человек думал над ответом.
func save(p, s, was string, existed bool) error {
	now, err := readText(p)
	if existed && (err != nil || now != was) || !existed && err == nil {
		return errors.New("файл изменился, пока ждали ответа; прочитай его заново")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(p); err == nil {
		mode = st.Mode().Perm()
	}
	return os.WriteFile(p, []byte(s), mode)
}

// tail хранит начало и конец вывода, чтобы бесконечный вывод не съел память.
type tail struct{ head, end []byte }

func (t *tail) Write(b []byte) (int, error) {
	n := len(b)
	if k := min(8000-len(t.head), n); k > 0 {
		t.head = append(t.head, b[:k]...)
		b = b[k:]
	}
	if t.end = append(t.end, b...); len(t.end) > 32000 {
		t.end = append([]byte(nil), t.end[len(t.end)-16000:]...)
	}
	return n, nil
}

func runCommand(ctx context.Context, dir, command string) (string, bool) {
	ctx2, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c := shellCommand(command)
	var o tail
	c.Dir, c.Stdout, c.Stderr, c.WaitDelay = dir, &o, &o, 2*time.Second
	if err := c.Start(); err != nil {
		return "Ошибка: " + err.Error(), false
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	var err error
	note := ""
	select {
	case err = <-done:
	case <-ctx2.Done():
		_ = killTree(c)
		<-done
		note = "Остановлено пользователем."
		if ctx.Err() == nil {
			note = "Остановлено: команда работала дольше 2 минут."
		}
	}
	out := clip(strings.TrimSpace(clean(strings.ToValidUTF8(string(o.head)+string(o.end), "?"))), 8000)
	var ee *exec.ExitError
	if note == "" && errors.As(err, &ee) {
		note = fmt.Sprintf("Код выхода: %d", ee.ExitCode())
	} else if note == "" && err != nil {
		note = "Ошибка: " + err.Error()
	}
	return strings.TrimSpace(out + "\n" + note), note == ""
}

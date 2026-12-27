package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Маленькая модель часто говорит «готово» раньше времени. Приложение ловит типичные промахи само.

var pyDefRe = regexp.MustCompile(`^([ \t]*)(?:async\s+)?(def|class)\s+(\w+)`)

// doubles находит в коде Python функции, которые определены дважды: работает только последняя, а правят обычно первую.
func doubles(t string) string {
	type place struct {
		indent int
		name   string
	}
	var up []place
	seen := map[string]int{}
	var l []string
	prev, quote := "", ""
	for i, line := range strings.Split(t, "\n") {
		if quote != "" { // внутри многострочного текста
			if strings.Contains(line, quote) {
				quote = ""
			}
			continue
		}
		for _, q := range []string{`"""`, "'''"} {
			if strings.Count(line, q) == 1 {
				quote = q
			}
		}
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		in := len(line) - len(strings.TrimLeft(line, " \t"))
		for len(up) > 0 && up[len(up)-1].indent >= in {
			up = up[:len(up)-1]
		}
		if m := pyDefRe.FindStringSubmatch(line); m != nil {
			where := ""
			for _, p := range up {
				where += p.name + "."
			}
			// под if и try одинаковые имена бывают нарочно, у свойств тоже
			flat := in == 0 || len(up) > 0
			if first := seen[where+m[3]]; first > 0 && flat && !strings.HasPrefix(prev, "@") && !strings.HasPrefix(prev, "else") && !strings.HasPrefix(prev, "except") {
				l = append(l, fmt.Sprintf("%s%s (строки %d и %d)", where, m[3], first, i+1))
			} else {
				seen[where+m[3]] = i + 1
			}
			up = append(up, place{in, m[3]})
		}
		prev = trim
	}
	if len(l) == 0 {
		return ""
	}
	return "\nВнимание: определено дважды: " + strings.Join(l[:min(len(l), 6)], ", ") + ". Python возьмёт только последнее. Оставь одно правильное, лишнее удали."
}

// spinning: модель пишет в файл одно и то же по кругу.
func spinning(args string) bool {
	n := len(args)
	if n < 1600 {
		return false
	}
	for _, size := range []int{60, 150, 400} {
		if n < size*6 {
			break
		}
		end := args[n-size:]
		if strings.Count(args, end) >= 6 && strings.Trim(end, ` \n#-=*_",`) != "" {
			return true
		}
	}
	return false
}

// projectTests запускает тесты проекта; пустая строка, если всё прошло или тестов нет.
func (s *Session) projectTests(ctx context.Context) string {
	py := python()
	if m := modeOf(s.mode()); py == "" || m != "auto" && m != "full" || s.fromWeb() {
		return ""
	}
	for _, dir := range []string{"", "tests", "test"} {
		d := filepath.Join(s.Dir, dir)
		l, _ := filepath.Glob(filepath.Join(d, "test_*.py"))
		if len(l) == 0 || len(l) > 40 {
			continue
		}
		pytest := false
		for _, f := range l {
			t, err := readText(f)
			if err != nil || noRunRe.MatchString(t) || inputRe.MatchString(t) {
				return ""
			}
			pytest = pytest || !strings.Contains(t, "unittest")
		}
		args := []string{"-m", "unittest", "discover", "-s", d, "-t", s.Dir}
		if dir != "" {
			if _, err := os.Stat(filepath.Join(d, "__init__.py")); err != nil {
				args = args[:5]
			}
		}
		if pytest {
			args = []string{"-m", "pytest", "-q", "-x", d}
		}
		out, ok := probe(ctx, s.Dir, 25*time.Second, py, args...)
		if ok || strings.Contains(out, "No module named pytest") || strings.Contains(out, "NO TESTS RAN") || strings.Contains(out, "no tests ran") || ctx.Err() != nil {
			if ok && out != "" {
				s.push(&Item{Kind: "tool", Tool: "check", Arg: "тесты проекта", State: "done"})
			}
			return ""
		}
		s.push(&Item{Kind: "tool", Tool: "check", Arg: "тесты проекта", State: "error", Out: out})
		return "Приложение запустило тесты проекта, и они не проходят:\n" + out + "\n\nНайди причину и исправь код. Сами тесты не меняй, если об этом не просили."
	}
	return ""
}

// recheck просит модель сверить сделанное с просьбой по пунктам; пусто, если просьба короткая.
func (s *Session) recheck(files []string) string {
	said := s.said()
	if len(said) == 0 || len(files) == 0 || len(files) > 6 {
		return ""
	}
	ask := said[len(said)-1]
	if len([]rune(ask)) < 180 { // мелкую просьбу делаем быстро
		return ""
	}
	var b strings.Builder
	for _, f := range files {
		if p, err := s.resolve(f); err == nil && s.inside(p) {
			if t, err := readText(p); err == nil {
				b.WriteString("\n=== " + f + "\n" + t + "\n")
			}
		}
	}
	if b.Len() == 0 || b.Len() > 14000 {
		return ""
	}
	return "Перед тем как закончить, проверь работу делом, а не глазами.\n\nПросьба была такая:\n" + clip(ask, 3000) + "\n\nФайлы сейчас:\n" + b.String() +
		"\nНапиши через write_file файл " + checkFile + ": на каждый пункт просьбы свой assert, вместе с крайними случаями и неверными данными. Ожидаемые значения бери из просьбы, а не из кода. Потом запусти его. Если assert не прошёл, найди, что не так, и исправь основной код."
}

const checkFile = "_check.py" // временный файл проверки, в конце приложение его убирает

// lostEdits: правки, которые модель задумала, но они ничего не изменили, и старый текст так и стоит на месте.
func (s *Session) lostEdits() string {
	s.mu.Lock()
	l := s.lost
	s.lost = nil
	s.mu.Unlock()
	for p, old := range l {
		if t, err := readText(p); err == nil && strings.Contains(t, old) {
			return "Правка в " + s.show(p) + " не применилась, там по-прежнему:\n" + clip(old, 1200) + "\n\nСделай её: реши, каким должен стать этот кусок, и замени его через edit_file или перепиши файл через write_file."
		}
	}
	return ""
}

var stuckNote = "\n\n(Уже третья неудача подряд, мелкие правки не помогают. Прочитай файл целиком, реши, каким он должен быть, и перепиши его полностью через write_file простым и понятным способом.)"

func pyNote(p, t string) string {
	if strings.ToLower(filepath.Ext(p)) != ".py" {
		return ""
	}
	return doubles(t)
}

// sweep убирает временный файл проверки, если его написала модель в этой работе.
func (s *Session) sweep() {
	s.mu.Lock()
	made, name := false, ""
	for i := len(s.Items) - 1; i >= 0 && s.Items[i].Kind != "user"; i-- {
		it := s.Items[i]
		made = made || it.Tool == "write_file" && it.State == "done" && filepath.Base(it.Arg) == checkFile && it.Del == 0
		if made && name == "" && filepath.Base(it.Arg) == checkFile {
			name = it.Arg
		}
	}
	s.mu.Unlock()
	if made && s.Dir != "" {
		if p, err := s.resolve(name); err == nil && s.inside(p) && filepath.Base(p) == checkFile {
			_ = os.Remove(p)
		}
	}
}

// tour: в начале работы модель сразу видит, какие файлы есть в проекте, и не забывает про нужный.
func (s *Session) tour() string {
	if s.Dir == "" {
		return ""
	}
	l, err := listFiles(s.Dir)
	if err != nil || !strings.Contains(l, "\n") { // пусто
		return ""
	}
	return "\n\n(Файлы проекта сейчас:\n" + clip(strings.TrimSpace(l), 1500) + ")"
}

// again замечает, что файл вернулся к виду, который в этой работе уже был: модель правит туда и обратно.
func (s *Session) again(p, old, next string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.views == nil {
		s.views = map[string]bool{}
	}
	s.views[p+"\x00"+old] = true
	if !s.views[p+"\x00"+next] {
		return ""
	}
	s.hot, s.ponder = true, true
	return "\nВнимание: точно таким файл уже был, и проверку он не прошёл. Ты меняешь одно и то же место туда и обратно, значит, причина не в нём. Прочитай весь файл и проверь остальные функции: ошибка в другом месте."
}

var promiseRe = regexp.MustCompile(`(?i)(^|[.!?:\n]\s*)(сейчас |теперь |сначала |тогда )?(пишу|создаю|создам|напишу|сделаю|делаю|добавлю|добавляю|исправлю|исправляю|перепишу|проверю|проверяю|посмотрю|читаю|запускаю|запущу|i'll |i will |let me |now i)(?:[^.!?\n]|\.\S){0,120}[.:…]?\s*$`)

// promised: ответ кончается обещанием что-то сделать, а не результатом.
func promised(t string) bool {
	t = strings.TrimSpace(t)
	return t != "" && len([]rune(t)) < 400 && (strings.HasSuffix(t, ":") || promiseRe.MatchString(t))
}

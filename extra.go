package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Prefs: личные настройки человека.
type Prefs struct {
	About    string    `json:"about"` // что Дофамину помнить во всех чатах
	Commands []Command `json:"commands"`
	NoWeb    bool      `json:"noweb,omitempty"` // не искать в интернете
	Name     string    `json:"name,omitempty"`  // как обращаться к человеку
	Lang     string    `json:"lang,omitempty"`
	Model    string    `json:"model,omitempty"` // prometium: своя модель вместо Lithium  // ru или en; пусто, если первое знакомство ещё не прошло
}

type Command struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

var (
	prefsMu sync.Mutex
	prefs   = Prefs{Commands: []Command{}}
)

func loadPrefs() {
	if b, err := os.ReadFile(filepath.Join(dataDir, "prefs.json")); err == nil {
		_ = json.Unmarshal(b, &prefs)
	}
	if prefs.Commands == nil {
		prefs.Commands = []Command{}
	}
}

func getPrefs() Prefs { prefsMu.Lock(); defer prefsMu.Unlock(); return prefs }

// setModel переключает модель и перезапускает её.
func setModel(m string) error {
	if m != "" && m != "prometium" {
		return errors.New("Нет такой модели")
	}
	prefsMu.Lock()
	p := prefs
	same := p.Model == m
	p.Model = m
	err := keepPrefs(p)
	prefsMu.Unlock()
	if err == nil && !same {
		stopModel()
		go setup(Config{Local: true})
	}
	return err
}

// setWho запоминает имя человека и язык.
func setWho(name, lang *string) error {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	p := prefs
	if name != nil {
		n := []rune(strings.Join(strings.Fields(clean(*name)), " "))
		p.Name = string(n[:min(len(n), 40)])
	}
	if lang != nil {
		if *lang != "ru" && *lang != "en" {
			return errors.New("Такого языка пока нет")
		}
		p.Lang = *lang
	}
	return keepPrefs(p)
}

func setPrefs(about *string, cmds *[]Command, noWeb *bool) error {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	p := prefs
	if about != nil {
		if len([]rune(*about)) > 2000 {
			return errors.New("Слишком длинно: в пожелания поместится 2000 символов")
		}
		p.About = strings.TrimSpace(*about)
	}
	if cmds != nil {
		p.Commands = []Command{}
		seen := map[string]bool{}
		for _, c := range *cmds {
			c.Name = strings.ToLower(strings.Trim(strings.Join(strings.Fields(clean(c.Name)), "-"), "/"))
			c.Text = strings.TrimSpace(c.Text)
			if c.Name == "" || c.Text == "" || len([]rune(c.Name)) > 40 || len([]rune(c.Text)) > 8000 {
				return errors.New("У команды должны быть короткое имя и текст")
			}
			if seen[c.Name] {
				return errors.New("Команда /" + c.Name + " уже есть")
			}
			seen[c.Name] = true
			p.Commands = append(p.Commands, c)
		}
		if len(p.Commands) > 50 {
			return errors.New("Команд уже 50, удали лишние")
		}
	}
	if noWeb != nil {
		p.NoWeb = *noWeb
	}
	return keepPrefs(p)
}

// keepPrefs пишет настройки на диск; prefsMu уже взят.
func keepPrefs(p Prefs) error {
	b, _ := json.MarshalIndent(p, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, "prefs.json"), b, 0o600); err != nil {
		return errors.New("Не смог сохранить настройки")
	}
	prefs = p
	hub.send(map[string]any{"t": "prefs", "prefs": p})
	return nil
}

// Undo: чем был файл до правки и чем стал.
type Undo struct {
	Path, Old, New string
	Existed        bool
}

func undoDir() string { return filepath.Join(dataDir, "undo") }

func (s *Session) keepUndo(i int, u Undo) {
	name := s.ID + "-" + strings.ReplaceAll(newID(), "/", "") + ".json"
	b, _ := json.Marshal(u)
	if os.MkdirAll(undoDir(), 0o700) != nil || os.WriteFile(filepath.Join(undoDir(), name), b, 0o600) != nil {
		return // правка сделана, просто без кнопки отмены
	}
	s.change(i, func(it *Item) { it.Undo = name })
}

// undo возвращает файл к виду до правки i, если после неё его никто не трогал.
func (s *Session) undo(i int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errors.New("Сначала дождись ответа или останови его")
	}
	if i < 0 || i >= len(s.Items) || s.Items[i].Undo == "" {
		return errors.New("Эту правку уже не вернуть")
	}
	it := s.Items[i]
	file := filepath.Join(undoDir(), filepath.Base(it.Undo))
	b, err := os.ReadFile(file)
	var u Undo
	if err != nil || json.Unmarshal(b, &u) != nil {
		return errors.New("Не нашёл прежний текст файла")
	}
	if now, err := readText(u.Path); err != nil || now != u.New {
		return errors.New("Файл " + it.Arg + " после этой правки менялся. Сначала верни более поздние правки")
	}
	if u.Existed {
		st, err := os.Stat(u.Path)
		if err == nil {
			err = os.WriteFile(u.Path, []byte(u.Old), st.Mode().Perm())
		}
		if err != nil {
			return errors.New("Не смог записать файл " + it.Arg)
		}
	} else if err := os.Remove(u.Path); err != nil {
		return errors.New("Не смог убрать файл " + it.Arg)
	}
	_ = os.Remove(file)
	it.Undo, it.State = "", "undone"
	s.Notes = append(s.Notes, "Пользователь отменил твою правку файла "+it.Arg+". Файл снова такой, как до неё.")
	hub.send(map[string]any{"t": "item", "id": s.ID, "i": i, "item": it})
	s.save()
	return nil
}

func dropFiles(dir, id string) {
	l, _ := filepath.Glob(filepath.Join(dir, id+"-*"))
	for _, p := range l {
		_ = os.Remove(p)
	}
}

// findFiles ищет файлы проекта по кусочку пути: для подсказки после @.
func findFiles(dir, q string) []string {
	q = strings.ToLower(filepath.ToSlash(q))
	type hit struct {
		p string
		n int
	}
	var l []hit
	seen := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		if seen++; seen > 20000 {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		low := strings.ToLower(rel)
		if !strings.Contains(low, q) {
			return nil
		}
		n := len(rel)
		if !strings.HasPrefix(strings.ToLower(d.Name()), q) {
			n += 1000
		}
		l = append(l, hit{rel, n})
		return nil
	})
	sort.Slice(l, func(i, j int) bool { return l[i].n < l[j].n || l[i].n == l[j].n && l[i].p < l[j].p })
	out := []string{}
	for _, h := range l[:min(len(l), 12)] {
		out = append(out, h.p)
	}
	return out
}

var atFile = regexp.MustCompile(`(?:^|\s)@(?:"([^"\n]+)"|([^\s@"]+))`)

// mentioned добавляет текст файлов, на которые человек сослался через @. Только файлы внутри проекта.
func (s *Session) mentioned(text string) (add string) {
	if s.Dir == "" {
		return ""
	}
	n := 0
	seen := map[string]bool{}
	for _, m := range atFile.FindAllStringSubmatch(text, 8) {
		name := m[1]
		if name == "" {
			name = strings.TrimRight(m[2], ".,;:!?)")
		}
		p, err := s.resolve(name)
		if err != nil || !s.inside(p) || seen[p] || n == 3 {
			continue
		}
		t, err := readText(p)
		if err != nil {
			continue
		}
		seen[p] = true
		n++
		add += "\n\nФайл " + s.show(p) + ":\n```\n" + clip(t, maxFile/3) + "\n```"
	}
	return
}

// find ищет слова в самих разговорах, не только в названиях.
func (st *Store) find(q string) []map[string]string {
	out := []map[string]string{}
	q = strings.ToLower(strings.TrimSpace(q))
	if len([]rune(q)) < 2 {
		return out
	}
	for _, h := range st.list() {
		s := st.get(h["id"].(string))
		if s == nil {
			continue
		}
		s.mu.Lock()
		for i := len(s.Items) - 1; i >= 0; i-- {
			it := s.Items[i]
			if it.Kind != "user" && it.Kind != "text" {
				continue
			}
			r, low := []rune(it.Text), []rune(strings.ToLower(it.Text))
			k := strings.Index(string(low), q)
			if k < 0 || len(r) != len(low) {
				continue
			}
			at := len([]rune(string(low)[:k]))
			snip := strings.NewReplacer("**", "", "`", "", "\n", " ", "\r", "").Replace(string(r[max(0, at-30):min(len(r), at+70)]))
			out = append(out, map[string]string{"id": s.ID, "text": snip})
			break
		}
		s.mu.Unlock()
		if len(out) == 20 {
			break
		}
	}
	return out
}

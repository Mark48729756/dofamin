package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png" // картинки, которые прикладывает человек
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Item: одна запись разговора на экране.
type Item struct {
	Kind  string     `json:"kind"` // user, text, think, tool, error
	Text  string     `json:"text,omitempty"`
	Tool  string     `json:"tool,omitempty"`
	Arg   string     `json:"arg,omitempty"`   // файл, команда или что ищем
	State string     `json:"state,omitempty"` // ask, run, done, refused, error
	Ask   string     `json:"ask,omitempty"`   // номер вопроса, пока ждём ответа
	Out   string     `json:"out,omitempty"`
	Diff  []DiffLine `json:"diff,omitempty"`
	Add   int        `json:"add,omitempty"`
	Del   int        `json:"del,omitempty"`
	Outer bool       `json:"outer,omitempty"` // вне папки проекта
	Img   string     `json:"img,omitempty"`   // снимок экрана
	X     float64    `json:"x,omitempty"`     // куда нажатие, от 0 до 1000
	Y     float64    `json:"y,omitempty"`
	Time  int64      `json:"time,omitempty"`
	Files []string   `json:"files,omitempty"`
	Links []Link     `json:"links,omitempty"` // источники поиска
	Need  string     `json:"need,omitempty"`  // какого пакета Python не хватает
	Why   string     `json:"why,omitempty"`   // чем опасна команда
	Undo  string     `json:"undo,omitempty"`  // можно вернуть файл как было
}

type DiffLine struct {
	S string `json:"s"` // "+", "-" или " "
	T string `json:"t"`
}

type Session struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Dir      string    `json:"dir"`      // пусто: просто чат
	Mode     string    `json:"mode"`     // ask, edits, plan
	Effort   string    `json:"effort"`   // сколько рассуждать: low, medium, high, max
	Computer bool      `json:"computer"` // можно предлагать управление компьютером
	Updated  time.Time `json:"updated"`
	Pin      bool      `json:"pin,omitempty"`
	Draft    bool      `json:"draft,omitempty"` // название пока из начала сообщения, модель придумает своё
	Items    []*Item   `json:"items"`
	Msgs     []Msg     `json:"msgs"`
	Notes    []string  `json:"notes,omitempty"` // что модель должна узнать со следующим сообщением

	mu      sync.Mutex
	cancel  context.CancelFunc
	waiting map[string]chan string
	asked   int
	gone    bool

	// только внутри идущего ответа
	desk    Desk
	free    bool              // разрешено управлять до конца задачи
	live    *exec.Cmd         // программа, которую человек запустил кнопкой
	hot     bool              // пишем заново другим способом
	lost    map[string]string // правки, которые ничего не изменили: файл и старый текст
	views   map[string]bool   // какими уже бывали файлы в этой работе: путь и содержимое
	quick   bool              // после раздумья вышла пустота: следующий ответ без раздумья
	ponder  bool              // перед следующим шагом подумать
	web     bool              // в этой работе читали страницы из интернета
	hidden  bool              // окно Дофамина убрано
	acting  atomic.Bool       // идёт управление: Esc в любой программе останавливает
	unwatch chan struct{}
	prev    image.Image // экран до действия
	same    string      // последнее действие и сколько раз подряд оно ничего не дало
	idle    int
}

type Store struct {
	mu  sync.Mutex
	all map[string]*Session
}

var store = &Store{all: map[string]*Session{}}

func (st *Store) file(id string) string { return filepath.Join(dataDir, "sessions", id+".json") }

func (st *Store) load() {
	es, _ := os.ReadDir(filepath.Join(dataDir, "sessions"))
	for _, e := range es {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		b, err := os.ReadFile(st.file(id))
		s := &Session{}
		if !ok || err != nil || json.Unmarshal(b, s) != nil || s.ID != id {
			continue
		}
		for _, it := range s.Items { // программу закрыли посреди работы
			if it.State == "ask" || it.State == "run" {
				it.State, it.Ask = "refused", ""
			}
		}
		s.Msgs = closeCalls(s.Msgs)
		st.all[id] = s
	}
}

// closeCalls дописывает ответы на вызовы инструментов, которые не успели выполниться.
func closeCalls(ms []Msg) []Msg {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Role == "tool" {
			continue
		}
		have := map[string]bool{}
		for _, m := range ms[i+1:] {
			have[m.CallID] = true
		}
		for _, c := range ms[i].Calls {
			if !have[c.ID] {
				ms = append(ms, Msg{Role: "tool", CallID: c.ID, Content: "Остановлено, действие не выполнено."})
			}
		}
		break
	}
	return ms
}

func newID() string { return strings.ToLower(rand.Text())[:16] }

func (st *Store) create(dir string) (*Session, error) {
	if dir != "" {
		abs, err := filepath.Abs(strings.Trim(strings.TrimSpace(dir), `"`))
		if err == nil {
			abs, err = filepath.EvalSymlinks(abs)
		}
		if err != nil {
			return nil, errors.New("Нет такой папки")
		}
		if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
			return nil, errors.New("Это не папка")
		}
		dir = abs
	}
	s := &Session{ID: newID(), Dir: dir, Mode: "auto", Updated: time.Now(), Items: []*Item{}}
	st.mu.Lock()
	st.all[s.ID] = s
	st.mu.Unlock()
	return s, nil
}

func (st *Store) get(id string) *Session { st.mu.Lock(); defer st.mu.Unlock(); return st.all[id] }

func (st *Store) snapshot() []*Session {
	st.mu.Lock()
	defer st.mu.Unlock()
	var l []*Session
	for _, s := range st.all {
		l = append(l, s)
	}
	return l
}

func (st *Store) list() []map[string]any {
	l := []map[string]any{}
	for _, s := range st.snapshot() {
		s.mu.Lock()
		if len(s.Items) > 0 {
			l = append(l, s.head())
		}
		s.mu.Unlock()
	}
	sort.Slice(l, func(i, j int) bool { return l[i]["updated"].(int64) > l[j]["updated"].(int64) })
	return l
}

func (st *Store) remove(s *Session) {
	s.stop()
	s.mu.Lock()
	s.gone = true
	_ = os.Remove(st.file(s.ID))
	dropFiles(shotsDir(), s.ID)
	dropFiles(undoDir(), s.ID)
	s.mu.Unlock()
	st.mu.Lock()
	delete(st.all, s.ID)
	st.mu.Unlock()
	hub.send(map[string]any{"t": "gone", "id": s.ID})
}

func (st *Store) stopAll() {
	for _, s := range st.snapshot() {
		s.stop()
		s.mu.Lock()
		s.save()
		s.mu.Unlock()
	}
}

// head, save и put вызываются под s.mu.
func (s *Session) head() map[string]any {
	return map[string]any{"id": s.ID, "title": s.Title, "dir": s.Dir, "mode": modeOf(s.Mode), "effort": effortOf(s.Effort), "computer": s.Computer, "pin": s.Pin,
		"updated": s.Updated.UnixMilli(), "running": s.cancel != nil, "waiting": len(s.waiting) > 0}
}

func (s *Session) save() {
	if s.gone || len(s.Items) == 0 {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	p := store.file(s.ID)
	if os.WriteFile(p+".tmp", b, 0o600) == nil {
		_ = os.Rename(p+".tmp", p)
	}
}

func (s *Session) sendHead() { hub.send(map[string]any{"t": "head", "head": s.head()}) }

func (s *Session) view() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.head()
	b, _ := json.Marshal(s.Items) // копия, чтобы не гоняться с работающим агентом
	h["items"] = json.RawMessage(b)
	return h
}

func (s *Session) push(it *Item) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items = append(s.Items, it)
	i := len(s.Items) - 1
	hub.send(map[string]any{"t": "item", "id": s.ID, "i": i, "item": it})
	return i
}

func (s *Session) change(i int, f func(*Item)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.Items[i])
	hub.send(map[string]any{"t": "item", "id": s.ID, "i": i, "item": s.Items[i]})
}

func (s *Session) grow(i int, d string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items[i].Text += d
	hub.send(map[string]any{"t": "add", "id": s.ID, "i": i, "d": d})
}

// Attach: то, что человек приложил к сообщению.
type Attach struct {
	Name string `json:"name"`
	Text string `json:"text"` // текст файла
	Data string `json:"data"` // картинка в base64
}

const maxFile = 24000 // символов: больше не поместится в память модели

// start начинает ответ. from >= 0: переспросить с этого сообщения, всё после него убирается.
func (s *Session) start(text string, files []Attach, from int) error {
	text = strings.TrimSpace(text)
	msg := Msg{Role: "user", Content: text}
	it := &Item{Kind: "user", Text: text, Time: time.Now().UnixMilli()}
	for _, f := range files {
		name := one(filepath.Base(f.Name), 80)
		it.Files = append(it.Files, name)
		if f.Data == "" {
			if strings.HasPrefix(name, "Скилл ") { // правила для этой просьбы, а не файл
				msg.Content += "\n\nДелай по этим правилам:\n" + clip(f.Text, 4000)
				continue
			}
			msg.Content += "\n\nФайл " + name + ":\n```\n" + clip(f.Text, maxFile) + "\n```"
			continue
		}
		if msg.Image != "" {
			return errors.New("За раз можно приложить одну картинку")
		}
		b, err := base64.StdEncoding.DecodeString(f.Data)
		if err != nil {
			return errors.New("Картинка не читается")
		}
		if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width*c.Height > 60e6 {
			return errors.New("Не могу открыть эту картинку. Подойдут PNG и JPEG")
		}
		im, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return errors.New("Картинка повреждена")
		}
		if msg.Image, err = s.saveShot(im); err != nil {
			return errors.New("Не смог сохранить картинку")
		}
		it.Img = msg.Image
	}
	if strings.TrimSpace(msg.Content) == "" && msg.Image == "" {
		return errors.New("Пустое сообщение")
	}
	seen := s.mentioned(text)
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return errors.New("Ответ ещё пишется")
	}
	if from >= 0 {
		if from >= len(s.Items) || s.Items[from].Kind != "user" {
			s.mu.Unlock()
			return errors.New("Сообщение не найдено")
		}
		if len(files) == 0 { // вложения остаются прежними
			it.Files, it.Img = s.Items[from].Files, s.Items[from].Img
		}
		old := s.Items[from].Text
		was := s.rewind(from)
		if len(files) == 0 && was != nil {
			msg.Image = was.Image
			if tail, ok := strings.CutPrefix(cmp.Or(was.Own, was.Content), old); ok {
				msg.Content = strings.TrimSpace(text + tail)
			}
		}
	}
	if msg.Own = msg.Content; seen != "" {
		msg.Content += seen
	}
	if s.Dir != "" && len(s.Msgs) == 0 {
		msg.Content += s.tour()
	}
	if len(s.Notes) > 0 {
		msg.Content += "\n\n(" + strings.Join(s.Notes, " ") + ")"
		s.Notes = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.web, s.hot, s.ponder, s.lost, s.views, s.quick = cancel, false, false, false, nil, map[string]bool{}, false
	if s.Title == "" {
		s.Draft = true
		if s.Title = one(text, 60); s.Title == "" {
			s.Title = it.Files[0]
		}
	}
	s.Updated = time.Now()
	s.sendHead()
	s.mu.Unlock()
	s.push(it)
	s.goTurn(ctx, cancel, &msg)
	return nil
}

// lastText: номер последнего текста ответа, если после него не было ничего, кроме паузы.
func (s *Session) lastText() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.Items) - 1; i >= 0; i-- {
		switch s.Items[i].Kind {
		case "text":
			return i
		case "more", "error":
			continue
		}
		return -1
	}
	return -1
}

// more продолжает работу после паузы.
func (s *Session) more() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return errors.New("Ответ ещё пишется")
	}
	n := len(s.Items) - 1
	if n < 0 || s.Items[n].Kind != "more" || s.Items[n].State != "wait" {
		s.mu.Unlock()
		return errors.New("Продолжать нечего")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.sendHead()
	s.mu.Unlock()
	s.change(n, func(it *Item) { it.State = "done" })
	s.goTurn(ctx, cancel, nil)
	return nil
}

func (s *Session) goTurn(ctx context.Context, cancel context.CancelFunc, first *Msg) {
	hushTitle()
	go func() {
		s.turn(ctx, first)
		s.endDesk()
		cancel()
		s.mu.Lock()
		s.cancel = nil
		s.Updated = time.Now()
		s.save()
		s.sendHead()
		s.mu.Unlock()
		s.entitle()
	}()
}

// rewind убирает сообщение from и всё после него; возвращает, что модель видела на его месте. Под s.mu.
func (s *Session) rewind(from int) *Msg {
	after := 0 // сколько сообщений человека идёт после него
	for _, it := range s.Items[from+1:] {
		if it.Kind == "user" {
			after++
		}
	}
	s.Items = s.Items[:from]
	hub.send(map[string]any{"t": "cut", "id": s.ID, "i": from})
	for i := len(s.Msgs) - 1; i >= 0; i-- {
		if s.Msgs[i].Role != "user" || s.Msgs[i].Auto {
			continue
		}
		if after == 0 {
			m := s.Msgs[i]
			s.Msgs = s.Msgs[:i]
			return &m
		}
		after--
	}
	s.Msgs = nil // начало разговора модель уже забыла
	return nil
}

func (s *Session) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Session) set(mode, effort *string, computer *bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode != nil && modeOf(*mode) == *mode {
		s.Mode = *mode
	}
	if effort != nil && effortOf(*effort) == *effort {
		s.Effort = *effort
	}
	if computer != nil {
		s.Computer = *computer && openDesk != nil
	}
	s.save()
	s.sendHead()
}

func (s *Session) rename(title string, pin *bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if title = one(strings.TrimSpace(title), 80); title != "" {
		s.Title, s.Draft = title, false
	}
	if pin != nil {
		s.Pin = *pin
	}
	s.save()
	s.sendHead()
}

func (s *Session) mode() string { s.mu.Lock(); defer s.mu.Unlock(); return s.Mode }

// ask показывает кнопки в карточке i и ждёт решения человека.
// always: можно ли ответить «всегда» (правки внутри проекта или управление до конца задачи).
func (s *Session) ask(ctx context.Context, i int, always bool) bool {
	c := make(chan string, 1)
	s.mu.Lock()
	s.asked++
	id := fmt.Sprintf("%d-%d", i, s.asked)
	if s.waiting == nil {
		s.waiting = map[string]chan string{}
	}
	s.waiting[id] = c
	s.save()
	s.sendHead()
	s.mu.Unlock()
	s.change(i, func(it *Item) { it.State, it.Ask = "ask", id })
	ans := "no"
	select {
	case ans = <-c:
	case <-ctx.Done():
	}
	s.mu.Lock()
	delete(s.waiting, id)
	if ans == "always" && always {
		if deskTool(s.Items[i].Tool) {
			s.free = true
		} else {
			s.Mode = "auto"
		}
	}
	s.sendHead()
	s.mu.Unlock()
	s.change(i, func(it *Item) {
		it.Ask = ""
		if it.State = "run"; ans == "no" {
			it.State = "refused"
		}
	})
	return ans != "no"
}

func (s *Session) answer(id string, ok, always bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.waiting[id]
	if c == nil {
		return
	}
	a := "no"
	if ok {
		a = "yes"
		if always {
			a = "always"
		}
	}
	select {
	case c <- a:
	default:
	}
}

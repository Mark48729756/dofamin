package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed site
var siteFS embed.FS

const webAddr = "127.0.0.1:8123"

// Hub рассылает события всем открытым окнам.
type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]bool
}

var hub = &Hub{subs: map[chan []byte]bool{}}

func (h *Hub) count() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.subs) }

func (h *Hub) add() chan []byte {
	c := make(chan []byte, 4096)
	h.mu.Lock()
	h.subs[c] = true
	h.mu.Unlock()
	return c
}

func (h *Hub) drop(c chan []byte) {
	h.mu.Lock()
	if h.subs[c] {
		delete(h.subs, c)
		close(c)
	}
	h.mu.Unlock()
}

func (h *Hub) send(v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- b:
		default: // окно не успевает: отключаем, оно подключится заново и всё перечитает
			delete(h.subs, c)
			close(c)
		}
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func bad(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func webHandler(host string) http.Handler {
	site, _ := fs.Sub(siteFS, "site")
	files := http.FileServerFS(site)
	_, port, _ := net.SplitHostPort(host)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Приложение умеет менять файлы, поэтому чужие сайты не должны до него дотянуться:
		// проверяем имя узла, источник и заголовок, который чужая страница послать не может.
		o := r.Header.Get("Origin")
		if (r.Host != host && r.Host != "localhost:"+port) || (o != "" && o != "http://"+r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if name, ok := strings.CutPrefix(r.URL.Path, "/api/"); ok {
			if r.Header.Get("X-Dofamin") != "1" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			api(w, r, name)
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, "/preview/"); ok { // страница из ответа: своя песочница, без сети и без доступа к приложению
			previewMu.Lock()
			t, ok := previews[id]
			previewMu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src data: blob:; frame-ancestors 'self'")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(t))
			return
		}
		if r.URL.Path == "/dofamin.exe" && runtime.GOOS == "windows" {
			p, err := os.Executable()
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Disposition", `attachment; filename="dofamin.exe"`)
			http.ServeFile(w, r, p)
			return
		}
		files.ServeHTTP(w, r)
	})
}

var (
	previewMu sync.Mutex
	previews  = map[string]string{}
)

func addPreview(t string) string {
	previewMu.Lock()
	defer previewMu.Unlock()
	if len(previews) > 20 {
		clear(previews)
	}
	id := newID()
	previews[id] = t
	return id
}

func api(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method == http.MethodGet {
		switch name {
		case "hello":
			reply(w, "dofamin")
		case "state":
			home, _ := os.UserHomeDir()
			reply(w, map[string]any{"version": version, "model": getState(), "sessions": store.list(), "home": home, "computer": openDesk != nil, "esc": runtime.GOOS == "windows" || os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("XDG_SESSION_TYPE") != "wayland", "prefs": getPrefs()})
		case "session":
			s := store.get(r.URL.Query().Get("id"))
			if s == nil {
				bad(w, "Чат не найден")
				return
			}
			reply(w, s.view())
		case "shot":
			n := filepath.Base(r.URL.Query().Get("name"))
			if !strings.HasSuffix(n, ".jpg") {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(shotsDir(), n))
		case "dirs":
			listDirs(w, r.URL.Query().Get("path"))
		case "files":
			d := r.URL.Query().Get("dir")
			if st, err := os.Stat(d); err != nil || !st.IsDir() {
				bad(w, "Нет такой папки")
				return
			}
			reply(w, findFiles(d, r.URL.Query().Get("q")))
		case "find":
			reply(w, store.find(r.URL.Query().Get("q")))
		case "events":
			events(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var q struct {
		ID, Dir, Text, Ask string
		From               *int
		Files              []Attach
		Pin                *bool
		Mode               *string
		Effort             *string
		NoWeb              *bool
		Computer           *bool
		OK, Always         bool
		About, Name, Lang  *string
		Model              *string
		Commands           *[]Command
		Item               int
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<20)).Decode(&q); err != nil {
		bad(w, "Не понял запрос")
		return
	}
	switch name {
	case "setup":
		go setup(Config{Local: true}) // модель только на этом ПК
		reply(w, true)
		return
	case "prefs":
		if err := setPrefs(q.About, q.Commands, q.NoWeb); err != nil {
			bad(w, err.Error())
			return
		}
		if q.Model != nil {
			if err := setModel(*q.Model); err != nil {
				bad(w, err.Error())
				return
			}
		}
		if q.Name != nil || q.Lang != nil {
			if err := setWho(q.Name, q.Lang); err != nil {
				bad(w, err.Error())
				return
			}
		}
		reply(w, true)
		return
	case "preview":
		reply(w, addPreview(q.Text))
		return
	case "ping": // окно не на виду, а ответ готов или нужен человек
		notify(one(q.Text, 160))
		reply(w, true)
		return
	case "cancel":
		cancelSetup()
		reply(w, true)
		return
	case "new":
		s, err := store.create(q.Dir)
		if err != nil {
			bad(w, err.Error())
			return
		}
		reply(w, s.view())
		return
	}
	s := store.get(q.ID)
	if s == nil {
		bad(w, "Чат не найден")
		return
	}
	switch name {
	case "send":
		if getState().Status != "ready" {
			bad(w, "Модель ещё не готова")
			return
		}
		from := -1
		if q.From != nil {
			from = max(0, *q.From)
		}
		if err := s.start(q.Text, q.Files, from); err != nil {
			bad(w, err.Error())
			return
		}
	case "install":
		if err := s.install(q.Item); err != nil {
			bad(w, err.Error())
			return
		}
	case "launch":
		if err := s.launch(q.Text); err != nil {
			bad(w, err.Error())
			return
		}
	case "more":
		if err := s.more(); err != nil {
			bad(w, err.Error())
			return
		}
	case "stop":
		s.stop()
	case "answer":
		s.answer(q.Ask, q.OK, q.Always)
	case "set":
		s.set(q.Mode, q.Effort, q.Computer)
		if q.Computer != nil && s.computer() {
			go func() { _ = needEyes(context.Background()) }() // заранее, чтобы не ждать при первом вопросе
		}
	case "rename":
		s.rename(q.Text, q.Pin)
	case "undo":
		if err := s.undo(q.Item); err != nil {
			bad(w, err.Error())
			return
		}
	case "folder":
		if s.Dir != "" {
			openPath(s.Dir)
		}
	case "delete":
		store.remove(s)
	default:
		http.NotFound(w, r)
		return
	}
	reply(w, true)
}

func events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	c := hub.add()
	defer hub.drop(c)
	_, _ = w.Write([]byte("{\"t\":\"hi\"}\n"))
	f.Flush()
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case b, ok := <-c:
			if !ok {
				return
			}
			_, _ = w.Write(b)
		case <-t.C:
			_, _ = w.Write([]byte("{}\n"))
		case <-r.Context().Done():
			return
		}
		f.Flush()
	}
}

// listDirs нужен для выбора папки проекта: браузерное окно не знает настоящих путей.
func listDirs(w http.ResponseWriter, p string) {
	if p == "" {
		p, _ = os.UserHomeDir()
	}
	p, err := filepath.Abs(p)
	if err != nil {
		bad(w, "Нет такой папки")
		return
	}
	es, err := os.ReadDir(p)
	if err != nil {
		bad(w, "Не могу открыть папку")
		return
	}
	dirs := []string{}
	for _, e := range es {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") {
			continue
		}
		if st, err := os.Stat(filepath.Join(p, n)); err == nil && st.IsDir() {
			dirs = append(dirs, n)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i]) < strings.ToLower(dirs[j]) })
	up := filepath.Dir(p)
	if up == p {
		up = ""
	}
	reply(w, map[string]any{"path": p, "up": up, "dirs": dirs, "drives": drives(), "sep": string(filepath.Separator)})
}

func startWeb() (string, error) {
	l, err := net.Listen("tcp", webAddr)
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return "", err
		}
	}
	host := l.Addr().String()
	go func() { _ = http.Serve(l, webHandler(host)) }()
	return "http://" + host + "/", nil
}

// runningCopy: если Дофамин уже запущен, возвращает его адрес и версию.
func runningCopy() (string, string) {
	get := func(name string, to any) bool {
		req, _ := http.NewRequest("GET", "http://"+webAddr+"/api/"+name, nil)
		req.Header.Set("X-Dofamin", "1")
		r, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			return false
		}
		defer r.Body.Close()
		return json.NewDecoder(r.Body).Decode(to) == nil
	}
	var hi string
	if !get("hello", &hi) || hi != "dofamin" {
		return "", ""
	}
	var st struct{ Version string }
	get("state", &st)
	return "http://" + webAddr + "/", st.Version
}

// replaceOld закрывает запущенную копию другой версии и ждёт, пока она освободит место.
func replaceOld() {
	stopCopy()
	for _, a := range []string{webAddr, strings.TrimPrefix(localURL, "http://")} {
		for i := 0; i < 80; i++ {
			c, err := net.DialTimeout("tcp", a, 300*time.Millisecond)
			if err != nil {
				break
			}
			c.Close()
			time.Sleep(100 * time.Millisecond)
		}
	}
}

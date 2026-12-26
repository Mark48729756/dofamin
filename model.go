package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	modelName = "Qwen3.5-4B-Q4_K_M.gguf"
	modelURL  = "https://huggingface.co/unsloth/Qwen3.5-4B-GGUF/resolve/e87f176479d0855a907a41277aca2f8ee7a09523/" + modelName
	modelSHA  = "00fe7986ff5f6b463e62455821146049db6f9313603938a70800d1fb69ef11a4"
	modelSize = 2740937888
	eyesFile  = "Qwen3.5-4B-mmproj-F16.gguf"
	eyesURL   = "https://huggingface.co/unsloth/Qwen3.5-4B-GGUF/resolve/e87f176479d0855a907a41277aca2f8ee7a09523/mmproj-F16.gguf"
	eyesSHA   = "cd88edcf8d031894960bb0c9c5b9b7e1fea6ebee02b9f7ce925a00d12891f864"
	eyesSize  = 672423616
	localURL  = "http://127.0.0.1:8177"
)

var (
	urlMu    sync.RWMutex
	modelAPI string
	modelKey string // ключ от большой модели, часть ссылки после #
	serverMu sync.Mutex
	server   *os.Process
	quick    = &http.Client{Timeout: 5 * time.Second}
	patient  = &http.Client{Timeout: 160 * time.Second}
)

func apiURL() string { urlMu.RLock(); defer urlMu.RUnlock(); return modelAPI }

// apiLink возвращает адрес вместе с ключом; только для config.json, в окно ключ не уходит.
func apiLink() string {
	urlMu.RLock()
	defer urlMu.RUnlock()
	if modelKey == "" {
		return modelAPI
	}
	return modelAPI + "#" + modelKey
}

// ask обращается к модели и подставляет ключ.
func ask(ctx context.Context, c *http.Client, method, path string, body io.Reader) (*http.Response, error) {
	urlMu.RLock()
	link, key := modelAPI+path, modelKey
	urlMu.RUnlock()
	req, err := http.NewRequestWithContext(ctx, method, link, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return c.Do(req)
}

func setURL(s string) error {
	s, key, _ := strings.Cut(strings.TrimSpace(s), "#")
	s = strings.TrimSuffix(strings.TrimRight(s, "/"), "/v1")
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("это не похоже на адрес")
	}
	if h := u.Hostname(); key != "" && u.Scheme == "http" && h != "127.0.0.1" && h != "localhost" {
		return errors.New("ссылка с ключом должна начинаться с https, иначе ключ могут перехватить")
	}
	urlMu.Lock()
	modelAPI, modelKey = s, key
	urlMu.Unlock()
	return nil
}

// health: 200 готова, 503 загружается, 0 нет связи.
func health() int {
	r, err := ask(context.Background(), quick, "GET", "/health", nil)
	if err != nil {
		return 0
	}
	r.Body.Close()
	return r.StatusCode
}

// connect будит модель, ждёт загрузку и проверяет ключ. Облако может просыпаться несколько минут.
func connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	cloud := strings.HasPrefix(apiURL(), "https://")
	noAnswer := errors.New("модель по этому адресу не отвечает")
	for {
		r, err := ask(ctx, patient, "GET", "/health", nil)
		if ctx.Err() == context.DeadlineExceeded {
			return errors.New("модель слишком долго просыпается, попробуй ещё раз")
		}
		if ctx.Err() != nil {
			return errors.New("остановлено")
		}
		code := 0
		if err == nil {
			r.Body.Close()
			code = r.StatusCode
		} else if ne, ok := err.(net.Error); !cloud || !ok || !ne.Timeout() {
			return noAnswer
		}
		if code == 200 {
			break
		}
		switch code {
		case 0, 303, 408, 500, 502, 503, 504:
		case 402, 429:
			return errors.New("облако не пускает: похоже, бесплатные часы на этот месяц кончились")
		case 404:
			return errors.New("модель в облаке не найдена, запусти файл Дофамина в Colab ещё раз")
		default:
			return noAnswer
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
	r, err := ask(ctx, quick, "GET", "/props", nil)
	if err != nil {
		return noAnswer
	}
	r.Body.Close()
	if r.StatusCode == 401 || r.StatusCode == 403 {
		return errors.New("ключ не подошёл, скопируй ссылку целиком")
	}
	return nil
}

// wake вызывается перед ответом: облачная модель могла заснуть, пока человек не писал.
func wake(ctx context.Context) error {
	st := getState()
	if st.Where == "local" || health() == 200 {
		return nil
	}
	setState(ModelState{Status: "loading", Where: st.Where})
	err := connect(ctx)
	setState(st) // ошибку покажем в чате; соединиться снова можно следующим сообщением
	return err
}

// eyes: модель запущена (или запускается) вместе с частью, которая видит картинки.
var (
	eyes   atomic.Bool
	eyesMu sync.Mutex
)

// needEyes готовит модель к снимкам экрана. На этом ПК докачивает зрение и перезапускает модель с ним.
func needEyes(ctx context.Context) error {
	eyesMu.Lock()
	defer eyesMu.Unlock()
	st := getState()
	if st.Where != "local" {
		if !sees() {
			return errors.New("эта модель не видит картинки")
		}
		return nil
	}
	if eyes.Load() && st.Status == "ready" && health() == 200 {
		return nil
	}
	stop := context.AfterFunc(ctx, cancelSetup)
	defer stop()
	again := func() {
		cancelSetup()
		stopModel()
		for i := 0; i < 50 && health() != 0; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		cfgMu.Lock()
		c := cfg
		cfgMu.Unlock()
		setup(c)
	}
	eyes.Store(true)
	again()
	if st = getState(); st.Status == "ready" {
		return nil
	}
	eyes.Store(false) // пусть хотя бы обычный чат работает
	again()
	return errors.New(st.Error)
}

func sees() bool {
	r, err := ask(context.Background(), quick, "GET", "/props", nil)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var p struct {
		M struct{ Vision bool } `json:"modalities"`
	}
	return json.NewDecoder(r.Body).Decode(&p) == nil && p.M.Vision
}

func contextSize() int {
	r, err := ask(context.Background(), quick, "GET", "/props", nil)
	if err != nil {
		return 8192
	}
	defer r.Body.Close()
	var p struct {
		D struct {
			N int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}
	if json.NewDecoder(r.Body).Decode(&p) != nil || p.D.N < 2048 {
		return 8192
	}
	return p.D.N
}

// ModelState показывает окну, что сейчас с моделью.
type ModelState struct {
	Status string `json:"status"` // none, download, loading, ready, error
	Label  string `json:"label,omitempty"`
	Have   int64  `json:"have,omitempty"`
	Total  int64  `json:"total,omitempty"`
	Error  string `json:"error,omitempty"`
	Where  string `json:"where,omitempty"` // local или адрес
	Own    bool   `json:"own,omitempty"`   // работает наша Lithium, а не просто основа
}

var (
	stateMu     sync.Mutex
	modelState  = ModelState{Status: "none"}
	setupCancel context.CancelFunc
	setupLock   sync.Mutex
)

func setState(m ModelState) {
	stateMu.Lock()
	modelState = m
	stateMu.Unlock()
	hub.send(map[string]any{"t": "model", "model": m})
}

func getState() ModelState { stateMu.Lock(); defer stateMu.Unlock(); return modelState }

func resumeModel() {
	if u := os.Getenv("DOFAMIN_URL"); u != "" { // для проверок и опытов: своя модель по адресу
		go setup(Config{URL: u})
		return
	}
	if st, err := os.Stat(filepath.Join(dataDir, modelName)); cfg.Local || err == nil && st.Size() == modelSize {
		go setup(Config{Local: true})
	}
}

func cancelSetup() {
	stateMu.Lock()
	f := setupCancel
	stateMu.Unlock()
	if f != nil {
		f()
	}
}

// setup подключает модель. Новый вызов отменяет предыдущий.
func setup(c Config) {
	cancelSetup()
	setupLock.Lock()
	defer setupLock.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stateMu.Lock()
	setupCancel = cancel
	stateMu.Unlock()
	where := "local"
	if !c.Local {
		where, _, _ = strings.Cut(c.URL, "#")
	}
	setState(ModelState{Status: "loading", Where: where})
	var err error
	if c.Local {
		setConfig(c)
		err = startLocal(ctx)
	} else if err = setURL(c.URL); err == nil {
		stopModel()
		if err = connect(ctx); err == nil {
			setConfig(Config{URL: apiLink()})
			where = apiURL()
		}
	}
	if err != nil {
		setState(ModelState{Status: "error", Error: err.Error(), Where: where})
		return
	}
	setState(ModelState{Status: "ready", Where: where, Own: c.Local && lithium.Load()})
}

func startLocal(ctx context.Context) error {
	if err := setURL(localURL); err != nil {
		return err
	}
	if health() == 200 {
		return nil
	}
	exe, err := engine(ctx)
	if err != nil {
		return fmt.Errorf("движок не установился: %w", err)
	}
	model := filepath.Join(dataDir, modelName)
	if st, e := os.Stat(model); e != nil || st.Size() != modelSize {
		if err = download(ctx, modelURL, model, modelSHA, "Скачиваю модель"); err != nil {
			return fmt.Errorf("модель не скачалась: %w. Скачанное сохранено, в следующий раз продолжу с этого места", err)
		}
	}
	if p := filepath.Join(dataDir, eyesFile); eyes.Load() {
		if st, e := os.Stat(p); e != nil || st.Size() != eyesSize {
			if err = download(ctx, eyesURL, p, eyesSHA, "Скачиваю зрение"); err != nil {
				return fmt.Errorf("зрение не скачалось: %w", err)
			}
		}
	}
	setState(ModelState{Status: "loading", Where: "local"})
	if err = launch(ctx, exe, model); err != nil {
		stopModel()
		return fmt.Errorf("модель не запустилась: %w. Подробности: %s", err, filepath.Join(dataDir, "model.log"))
	}
	return nil
}

// trainedName: наша обученная часть, модель Lithium. Без неё работает основа с описанным характером.
const trainedName = "lithium.gguf"

// trainedURL: переменная ради проверок.
var trainedURL = "https://mark48729756.github.io/dofamin/files/lithium.gguf"

// lithiumSHA вписывает сборка (rel.sh). Из «Загрузок» берём только ровно тот файл, который выпустили мы.
var lithiumSHA string

// lithium: с чем модель запущена сейчас, для подписи в окне.
var lithium atomic.Bool

func isGGUF(b []byte) bool { return len(b) > 4 && string(b[:4]) == "GGUF" }

// trained ищет Lithium рядом с программой и в «Загрузках», запоминает копию и возвращает путь к ней.
func trained() string {
	saved := filepath.Join(dataDir, trainedName)
	var found []byte
	if len(embedded) > 0 { // Lithium уже внутри программы
		if fileSum(saved) == lithiumSHA {
			return saved
		}
		found = embedded
	} else if exe, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), trainedName)); err == nil && isGGUF(b) && (lithiumSHA == "" || fmt.Sprintf("%x", sha256.Sum256(b)) == lithiumSHA) {
			found = b
		}
	}
	if found == nil && lithiumSHA != "" && fileSum(saved) != lithiumSHA {
		for _, d := range downloadDirs() {
			var ps []string // браузер мог назвать «lithium (1).gguf», а архив с сайтом распаковаться в папку
			for _, in := range []string{"", "*", filepath.Join("*", "*")} {
				l, _ := filepath.Glob(filepath.Join(d, in, "lithium*.gguf"))
				ps = append(ps, l...)
			}
			for _, p := range ps {
				if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() || st.Size() > 1<<30 {
					continue
				}
				if b, err := os.ReadFile(p); err == nil && isGGUF(b) && fmt.Sprintf("%x", sha256.Sum256(b)) == lithiumSHA {
					found = b
				}
			}
		}
	}
	// файла нигде нет или он от прошлой версии: берём с нашего сайта, сумма вписана в программу
	if found == nil && lithiumSHA != "" && fileSum(saved) != lithiumSHA {
		ctx, stop := context.WithTimeout(context.Background(), 20*time.Minute)
		defer stop()
		if download(ctx, trainedURL, saved+".new", lithiumSHA, "Скачиваю Lithium") == nil && os.Rename(saved+".new", saved) == nil {
			return saved
		}
	}
	if found != nil {
		tmp := saved + ".tmp"
		if os.WriteFile(tmp, found, 0o600) == nil && os.Rename(tmp, saved) == nil {
			return saved
		}
	}
	if _, err := os.Stat(saved); err == nil {
		return saved
	}
	return ""
}

func fileSum(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func downloadDirs() (l []string) {
	h, err := os.UserHomeDir()
	if err != nil {
		return
	}
	// в Linux папка может называться как угодно, её имя записано здесь
	b, _ := os.ReadFile(filepath.Join(h, ".config", "user-dirs.dirs"))
	for _, ln := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(ln), "XDG_DOWNLOAD_DIR="); ok {
			l = append(l, strings.Replace(strings.Trim(v, `"`), "$HOME", h, 1))
		}
	}
	return append(l, filepath.Join(h, "Downloads"), filepath.Join(h, "Загрузки"))
}

func launch(ctx context.Context, exe, model string) error {
	log, err := os.Create(filepath.Join(dataDir, "model.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	args := []string{"-m", model, "--host", "127.0.0.1", "--port", "8177", "-c", "16384", "-np", "1", "--jinja"}
	p := trained()
	if lithium.Store(p != ""); p != "" {
		args = append(args, "--lora", p)
	}
	if eyes.Load() {
		args = append(args, "--mmproj", filepath.Join(dataDir, eyesFile))
	}
	c := exec.Command(exe, args...)
	c.Dir, c.Stdout, c.Stderr = filepath.Dir(exe), log, log
	background(c)
	if err := c.Start(); err != nil {
		return err
	}
	dieWithUs(c.Process)
	serverMu.Lock()
	server = c.Process
	serverMu.Unlock()
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for i := 0; i < 300; i++ {
		select {
		case <-ctx.Done():
			return errors.New("остановлено")
		case e := <-done:
			return fmt.Errorf("программа закрылась (%v)", e)
		case <-t.C:
			if health() == 200 {
				return nil
			}
		}
	}
	return errors.New("слишком долго загружается")
}

func stopModel() {
	serverMu.Lock()
	defer serverMu.Unlock()
	if server != nil {
		_ = server.Kill()
		server = nil
	}
}

// Движок берём из одной закреплённой сборки, которую сами проверили, вместе с контрольными суммами.
// «Последний выпуск» не годится: с версии 1.x там лежит только ссылка на другую сборку.
const engineBuild = "b13718"

var engineFor = map[string][2]string{
	"windows/amd64": {"win-vulkan-x64.zip", "5d23e70dfc05201518b05ec7d5b3f475c8a068febf9faf86e79d6d717597f5af"},
	"windows/arm64": {"win-cpu-arm64.zip", "6497a5d62c2417701ce5d7ec1080df771ca4f9cb6acee4f2d6c2785d67832ed9"},
	"linux/amd64":   {"ubuntu-vulkan-x64.tar.gz", "9ca5934106f32a8ddaf6d73553c91fae6402bb880bc48e373e087f0de7037a81"},
	"linux/arm64":   {"ubuntu-arm64.tar.gz", "1c5379eb3ff660da4472248c08b17ea96bba4b433c4350ce69fe2aa017d7891b"},
	"darwin/arm64":  {"macos-arm64.tar.gz", "51e7cdb802fd2cf885bee0ef85ae0af97c4d39527b25d0cc19825ac86fbfd852"},
}

// engine возвращает путь к llama-server, при необходимости скачивая официальную сборку llama.cpp.
func engine(ctx context.Context) (string, error) {
	if p := os.Getenv("DOFAMIN_ENGINE"); p != "" {
		return p, nil
	}
	dir := filepath.Join(dataDir, "engine")
	if p := findServer(dir); p != "" {
		return p, nil
	}
	a, ok := engineFor[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", errors.New("для этого компьютера готовой сборки нет")
	}
	name := "llama-" + engineBuild + "-bin-" + a[0]
	pack := filepath.Join(dataDir, name)
	if err := download(ctx, "https://github.com/ggml-org/llama.cpp/releases/download/"+engineBuild+"/"+name, pack, a[1], "Скачиваю движок"); err != nil {
		return "", err
	}
	tmp := dir + ".tmp"
	os.RemoveAll(tmp)
	unpack := unzip
	if strings.HasSuffix(name, ".tar.gz") {
		unpack = untar
	}
	if err := unpack(pack, tmp); err != nil {
		return "", err
	}
	os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	os.Remove(pack)
	if p := findServer(dir); p != "" {
		return p, nil
	}
	return "", errors.New("в архиве нет llama-server")
}

func findServer(dir string) (found string) {
	want := "llama-server"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == want {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return
}

func unzip(src, dst string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if !filepath.IsLocal(f.Name) {
			return fmt.Errorf("подозрительный путь в архиве: %s", f.Name)
		}
		p := filepath.Join(dst, f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err == nil {
			_, err = io.Copy(w, r)
			if e := w.Close(); err == nil {
				err = e
			}
		}
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !filepath.IsLocal(h.Name) {
			return fmt.Errorf("подозрительный путь в архиве: %s", h.Name)
		}
		p := filepath.Join(dst, h.Name)
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeSymlink {
			continue
		}
		if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if h.Typeflag == tar.TypeSymlink { // libllama.so -> libllama.so.1: только на соседний файл
			if h.Linkname != filepath.Base(h.Linkname) || h.Linkname == ".." {
				return fmt.Errorf("подозрительная ссылка в архиве: %s", h.Name)
			}
			if err = os.Symlink(h.Linkname, p); err != nil {
				return err
			}
			continue
		}
		w, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		if e := w.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
}

// download качает с продолжением и сверяет SHA-256.
func download(ctx context.Context, link, dst, sum, label string) error {
	part := dst + ".part"
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	switch r.StatusCode {
	case 206:
	case 200:
		have, mode = 0, os.O_CREATE|os.O_WRONLY|os.O_TRUNC
	case 416: // уже скачано целиком
		r.Body.Close()
		r.Body = http.NoBody
		r.ContentLength = 0
	default:
		return fmt.Errorf("сервер ответил %s", r.Status)
	}
	f, err := os.OpenFile(part, mode, 0o644)
	if err != nil {
		return err
	}
	total, last := have+r.ContentLength, time.Now()
	buf := make([]byte, 1<<20)
	for {
		n, e := r.Body.Read(buf)
		if n > 0 {
			if _, err = f.Write(buf[:n]); err != nil {
				break
			}
			have += int64(n)
			if time.Since(last) > 300*time.Millisecond {
				last = time.Now()
				setState(ModelState{Status: "download", Label: label, Have: have, Total: total, Where: "local"})
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			err = e
			break
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		if ctx.Err() != nil {
			return errors.New("остановлено")
		}
		return err
	}
	setState(ModelState{Status: "loading", Label: "Проверяю скачанное", Where: "local"})
	h := sha256.New()
	if f, err = os.Open(part); err != nil {
		return err
	}
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		os.Remove(part)
		return errors.New("файл повреждён, контрольная сумма не совпала; попробуй ещё раз")
	}
	return os.Rename(part, dst)
}

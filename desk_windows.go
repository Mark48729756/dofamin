package main

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	dwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
)

func w32(dll *syscall.LazyDLL, name string, a ...uintptr) uintptr {
	p := dll.NewProc(name)
	if p.Find() != nil { // старая Windows без этой функции
		return 0
	}
	r, _, _ := p.Call(a...)
	return r
}

type winRect struct{ L, T, R, B int32 }
type winPoint struct{ X, Y int32 }

type winDesk struct {
	area   image.Rectangle // монитор, на котором работаем
	all    image.Rectangle // все мониторы вместе
	px, py int
	moved  bool
	folded []uintptr
	ownEsc atomic.Int64
}

var dpiOnce sync.Once

var openDesk = func(context.Context) (Desk, error) {
	dpiOnce.Do(func() { // иначе при масштабе 125% координаты и снимок не совпадут
		if w32(user32, "SetProcessDpiAwarenessContext", ^uintptr(3)) == 0 {
			w32(user32, "SetProcessDPIAware")
		}
	})
	m := func(i uintptr) int { return int(int32(w32(user32, "GetSystemMetrics", i))) }
	d := &winDesk{all: image.Rect(m(76), m(77), m(76)+m(78), m(77)+m(79))}
	if d.all.Empty() {
		return nil, errors.New("не вижу экрана")
	}
	d.area = image.Rect(0, 0, m(0), m(1))
	p := d.pointer()
	mi := struct {
		size       uint32
		full, work winRect
		flags      uint32
	}{size: 40}
	if h := w32(user32, "MonitorFromPoint", *(*uintptr)(unsafe.Pointer(&p)), 2); h != 0 && w32(user32, "GetMonitorInfoW", h, uintptr(unsafe.Pointer(&mi))) != 0 {
		d.area = image.Rect(int(mi.full.L), int(mi.full.T), int(mi.full.R), int(mi.full.B))
	}
	return d, nil
}

func (d *winDesk) pointer() (p winPoint) {
	w32(user32, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	return
}

func (d *winDesk) close() {}

func (d *winDesk) shot(context.Context) (image.Image, error) {
	runtime.LockOSThread() // контексты рисования живут в своём потоке
	defer runtime.UnlockOSThread()
	w, h := d.area.Dx(), d.area.Dy()
	sc := w32(user32, "GetDC", 0)
	if sc == 0 {
		return nil, errors.New("Windows не дала снять экран")
	}
	defer w32(user32, "ReleaseDC", 0, sc)
	mem := w32(gdi32, "CreateCompatibleDC", sc)
	defer w32(gdi32, "DeleteDC", mem)
	bm := w32(gdi32, "CreateCompatibleBitmap", sc, uintptr(w), uintptr(h))
	if bm == 0 {
		return nil, errors.New("не хватило памяти на снимок")
	}
	defer w32(gdi32, "DeleteObject", bm)
	old := w32(gdi32, "SelectObject", mem, bm)
	ok := w32(gdi32, "BitBlt", mem, 0, 0, uintptr(w), uintptr(h), sc, uintptr(d.area.Min.X), uintptr(d.area.Min.Y), 0x40CC0020) // SRCCOPY | CAPTUREBLT
	w32(gdi32, "SelectObject", mem, old)
	if ok == 0 {
		return nil, errors.New("экран сейчас недоступен. Возможно, он заблокирован или открыт запрос администратора")
	}
	hd := struct {
		size            uint32
		w, h            int32
		planes, bits    uint16
		comp, sizeImage uint32
		xppm, yppm      int32
		used, important uint32
		colors          [4]uint32
	}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	raw := make([]byte, w*h*4)
	if w32(gdi32, "GetDIBits", mem, bm, 0, uintptr(h), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&hd)), 0) == 0 {
		return nil, errors.New("снимок не прочитался")
	}
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	bgrx(im.Pix, raw)
	return im, nil
}

func bgrx(dst, src []byte) {
	for i := 0; i+3 < len(src); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
	}
}

// INPUT из winuser.h для 64-битной Windows: тип, отступ и 32 байта мыши или клавиатуры
type mouseIn struct {
	kind, _     uint32
	dx, dy      int32
	data, flags uint32
	time, _     uint32
	extra       uintptr
}
type keyIn struct {
	kind, _  uint32
	vk, scan uint16
	flags    uint32
	time, _  uint32
	extra    uintptr
	_        uint64
}

func sent(n uintptr) error {
	if n == 0 {
		return errors.New("Windows не приняла действие. Возможно, поверх открыт запрос администратора")
	}
	return nil
}

func mouse(flags, data uint32, x, y int32) error {
	in := mouseIn{dx: x, dy: y, data: data, flags: flags}
	return sent(w32(user32, "SendInput", 1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)))
}

func keyboard(vk, scan uint16, flags uint32) error {
	in := keyIn{kind: 1, vk: vk, scan: scan, flags: flags}
	return sent(w32(user32, "SendInput", 1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)))
}

func (d *winDesk) move(x, y float64) error {
	px := d.area.Min.X + min(int(x*float64(d.area.Dx())), d.area.Dx()-1)
	py := d.area.Min.Y + min(int(y*float64(d.area.Dy())), d.area.Dy()-1)
	n := func(v, from, size int) int32 { return int32(((v-from)*65536 + size/2) / max(size, 1)) }
	err := mouse(0xC001, 0, n(px, d.all.Min.X, d.all.Dx()), n(py, d.all.Min.Y, d.all.Dy())) // MOVE | ABSOLUTE | VIRTUALDESK
	w32(user32, "SetCursorPos", uintptr(px), uintptr(py))                                   // точно в пиксель
	d.px, d.py, d.moved = px, py, true
	return err
}

func (d *winDesk) taken() bool {
	p := d.pointer()
	dx, dy := int(p.X)-d.px, int(p.Y)-d.py
	return d.moved && dx*dx+dy*dy > 30*30
}

func (d *winDesk) button(b int, down bool) error {
	f := map[int]uint32{1: 0x2, 2: 0x20, 3: 0x8}[b]
	if !down {
		f <<= 1
	}
	return mouse(f, 0, 0, 0)
}

func (d *winDesk) wheel(steps int) error {
	n, k := steps, int32(-120)
	if n < 0 {
		n, k = -n, 120
	}
	for ; n > 0; n-- {
		if err := mouse(0x800, uint32(k), 0, 0); err != nil {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
	return nil
}

// клавиши Windows по кодам evdev; буквы и цифры добавляет winKeys
var winKeys = func() map[int]uint16 {
	m := map[int]uint16{1: 0x1B, 14: 0x08, 15: 0x09, 28: 0x0D, 29: 0x11, 42: 0x10, 56: 0x12, 57: 0x20, 58: 0x14, 87: 0x7A, 88: 0x7B, 12: 0xBD, 13: 0xBB, 26: 0xDB, 27: 0xDD,
		39: 0xBA, 40: 0xDE, 41: 0xC0, 43: 0xDC, 51: 0xBC, 52: 0xBE, 53: 0xBF, 99: 0x2C, 102: 0x24, 103: 0x26, 104: 0x21, 105: 0x25, 106: 0x27, 107: 0x23, 108: 0x28, 109: 0x22, 110: 0x2D, 111: 0x2E, 125: 0x5B}
	for k, code := range keyCodes {
		if len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z' || k[0] >= '0' && k[0] <= '9') {
			m[code] = uint16(strings.ToUpper(k)[0])
		}
	}
	for i := 0; i < 10; i++ {
		m[59+i] = 0x70 + uint16(i) // F1-F10
	}
	return m
}()

func (d *winDesk) key(code int, down bool) error {
	if code == keyCodes["esc"] {
		d.ownEsc.Store(time.Now().UnixMilli())
	}
	vk, flags := winKeys[code], uint32(0)
	if vk == 0 {
		return errors.New("нет такой клавиши в Windows")
	}
	if code >= 99 { // стрелки, Home, Delete и Win: «расширенные» клавиши
		flags = 0x1
	}
	if !down {
		flags |= 0x2
	}
	return keyboard(vk, uint16(w32(user32, "MapVirtualKeyW", uintptr(vk), 0)), flags)
}

func (d *winDesk) text(s string) error {
	for _, r := range strings.ReplaceAll(s, "\r", "") {
		var err error
		switch r {
		case '\n':
			err = errors.Join(d.key(28, true), d.key(28, false))
		case '\t':
			err = errors.Join(d.key(15, true), d.key(15, false))
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				err = errors.Join(err, keyboard(0, u, 0x4), keyboard(0, u, 0x6)) // UNICODE: раскладка не важна
			}
		}
		if err != nil {
			return err
		}
		time.Sleep(6 * time.Millisecond)
	}
	return nil
}

func (d *winDesk) canShow() bool { return true }

func (d *winDesk) escaped() bool {
	return w32(user32, "GetAsyncKeyState", 0x1B)&0x8000 != 0 && time.Now().UnixMilli()-d.ownEsc.Load() > 500
}

type winWindow struct {
	h     uintptr
	title string
	own   bool // окно Дофамина
}

var (
	enumMu   sync.Mutex
	enumList []uintptr
	enumFn   = syscall.NewCallback(func(h, _ uintptr) uintptr { enumList = append(enumList, h); return 1 })
)

func winText(proc string, h uintptr) string {
	b := make([]uint16, 512)
	w32(user32, proc, h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}

// listWindows: видимые окна с заголовком, сверху вниз.
func listWindows() (l []winWindow) {
	enumMu.Lock()
	enumList = nil
	w32(user32, "EnumWindows", enumFn, 0)
	hs := enumList
	enumMu.Unlock()
	for _, h := range hs {
		if w32(user32, "IsWindowVisible", h) == 0 {
			continue
		}
		title, class := winText("GetWindowTextW", h), winText("GetClassNameW", h)
		if title == "" || class == "Progman" || class == "Shell_TrayWnd" {
			continue
		}
		var cloaked uint32 // спящие приложения из магазина считаются видимыми, хотя их не видно
		w32(dwmapi, "DwmGetWindowAttribute", h, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
		if cloaked != 0 {
			continue
		}
		own := strings.HasPrefix(class, "Chrome_WidgetWin") && (title == "Дофамин" || strings.HasSuffix(title, "· Дофамин") || title == "Dopamine" || strings.HasSuffix(title, "· Dopamine"))
		l = append(l, winWindow{h, title, own})
	}
	return
}

func (d *winDesk) windows() (active string, all []string) {
	fg := w32(user32, "GetForegroundWindow")
	for _, w := range listWindows() {
		if w.own {
			continue
		}
		if all = append(all, w.title); w.h == fg {
			active = w.title
		}
	}
	return
}

func raise(h uintptr) {
	if w32(user32, "IsIconic", h) != 0 {
		w32(user32, "ShowWindow", h, 9) // SW_RESTORE
	}
	_ = keyboard(0x12, 0, 0) // без нажатия Alt Windows не даёт программе вывести чужое окно вперёд
	w32(user32, "SetForegroundWindow", h)
	_ = keyboard(0x12, 0, 0x2)
}

func (d *winDesk) focus(name string) bool {
	var best uintptr
	score := 24
	for _, w := range listWindows() {
		if p := matchApp(name, []string{w.title}); !w.own && p > score {
			best, score = w.h, p
		}
	}
	if best != 0 {
		raise(best)
	}
	return best != 0
}

func (d *winDesk) window(hide bool) error {
	if !hide {
		for _, h := range d.folded {
			raise(h)
		}
		d.folded = nil
		return nil
	}
	for _, w := range listWindows() {
		if w.own && w32(user32, "IsIconic", w.h) == 0 {
			w32(user32, "ShowWindow", w.h, 6) // SW_MINIMIZE
			d.folded = append(d.folded, w.h)
		}
	}
	if len(d.folded) == 0 {
		return errors.New("окно не найдено")
	}
	return nil
}

func shellOpen(target string) bool {
	t, err := syscall.UTF16PtrFromString(target)
	return err == nil && w32(shell32, "ShellExecuteW", 0, 0, uintptr(unsafe.Pointer(t)), 0, 0, 1) > 32
}

func openPath(p string) { shellOpen(p) }

// notify: окно Дофамина мигает на панели задач и звучит обычный сигнал Windows.
func notify(string) {
	for _, w := range listWindows() {
		if w.own {
			f := struct {
				size           uint32
				h              uintptr
				flags, n, wait uint32
			}{h: w.h, flags: 0xE} // мигать, пока человек не откроет окно
			f.size = uint32(unsafe.Sizeof(f))
			w32(user32, "FlashWindowEx", uintptr(unsafe.Pointer(&f)))
		}
	}
	w32(user32, "MessageBeep", 0x40)
}

type startApp struct{ Name, AppID, path string }

var (
	appsMu   sync.Mutex
	appsList []startApp
	appsTime time.Time
)

// startApps: всё, что есть в меню «Пуск», вместе с приложениями из магазина.
func startApps(ctx context.Context) []startApp {
	appsMu.Lock()
	defer appsMu.Unlock()
	if len(appsList) > 0 && time.Since(appsTime) < 10*time.Minute {
		return appsList
	}
	var l []startApp
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8; ConvertTo-Json -Compress @(Get-StartApps)")
	background(c)
	if b, err := c.Output(); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	if len(l) == 0 { // PowerShell запрещён: читаем ярлыки сами
		for _, d := range []string{os.Getenv("ProgramData"), os.Getenv("AppData")} {
			_ = filepath.WalkDir(filepath.Join(d, `Microsoft\Windows\Start Menu\Programs`), func(p string, e os.DirEntry, err error) error {
				if n, ok := strings.CutSuffix(filepath.Base(p), ".lnk"); err == nil && !e.IsDir() && ok {
					l = append(l, startApp{Name: n, path: p})
				}
				return nil
			})
		}
	}
	for n, p := range map[string]string{"Блокнот": "notepad.exe", "Калькулятор": "calc.exe", "Проводник": "explorer.exe", "Параметры": "ms-settings:", "Paint": "mspaint.exe"} {
		l = append(l, startApp{Name: n, path: p})
	}
	appsList, appsTime = l, time.Now()
	return l
}

func openApp(name string) (string, error) {
	name = strings.TrimSpace(name)
	apps := startApps(context.Background())
	var best *startApp
	score := 0
	for i := range apps {
		if p := matchApp(name, []string{apps[i].Name}); p > score {
			best, score = &apps[i], p
		}
	}
	if score < 100 && webLink.MatchString(name) {
		if name = fullLink(name); !shellOpen(name) {
			return "", errors.New("не нашёл, чем открыть сайт")
		}
		return "Открываю сайт " + name + ". Вот экран.", nil
	}
	if best == nil {
		var l []string
		for _, a := range apps {
			l = append(l, a.Name)
		}
		sort.Strings(l)
		return "", errors.New("нет такой программы. Есть: " + clip(strings.Join(l, ", "), 1500))
	}
	target := best.path
	if best.AppID != "" {
		target = `shell:AppsFolder\` + best.AppID
	}
	if !shellOpen(target) {
		return "", errors.New("не получилось запустить " + best.Name)
	}
	return "Открываю: " + best.Name + ". Вот экран.", nil
}

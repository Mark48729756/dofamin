//go:build !windows

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

// В Wayland программы не могут сами трогать мышь и экран. Есть системный запрос
// «удалённое управление» (xdg-desktop-portal): человек разрешает его в окне самой системы.
const (
	portalName = "org.freedesktop.portal.Desktop"
	portalPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	remote     = "org.freedesktop.portal.RemoteDesktop"
)

type portal struct {
	c       *dbus.Conn
	o       dbus.BusObject
	session dbus.ObjectPath
	stream  uint32
	x, y    int // положение и размер монитора в точках рабочего стола
	w, h    int
	kde     bool
	ended   atomic.Bool
}

type opts = map[string]dbus.Variant

func openPortal(ctx context.Context) (Desk, error) {
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, errors.New("нет связи с рабочим столом (D-Bus): " + err.Error())
	}
	d := &portal{c: c, o: c.Object(portalName, portalPath)}
	if err := d.open(ctx); err != nil {
		d.close()
		return nil, err
	}
	return d, nil
}

func (d *portal) open(ctx context.Context) error {
	first, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_ = d.o.CallWithContext(first, "org.freedesktop.host.portal.Registry.Register", 0, "dofamin", opts{}).Err // чтобы в запросе было имя Дофамина
	_ = d.c.BusObject().CallWithContext(first, "org.freedesktop.DBus.NameHasOwner", 0, "org.kde.KWin").Store(&d.kde)
	var v dbus.Variant
	if err := d.o.CallWithContext(first, "org.freedesktop.DBus.Properties.Get", 0, remote, "version").Store(&v); err != nil {
		if first.Err() != nil {
			return errors.New("рабочий стол не отвечает на запрос управления (служба xdg-desktop-portal)")
		}
		return errors.New("этот рабочий стол на Wayland не даёт программам управлять мышью. Помогает вход в сеанс X11: его выбирают на экране входа")
	}
	r, err := d.request(ctx, 20*time.Second, remote+".CreateSession", func(o opts) []any {
		o["session_handle_token"] = dbus.MakeVariant("dofamin" + rand.Text()[:10])
		return []any{o}
	})
	if err != nil {
		return err
	}
	h, _ := r["session_handle"].Value().(string)
	if d.session = dbus.ObjectPath(h); !d.session.IsValid() {
		return errors.New("система не создала сеанс управления")
	}
	saved := filepath.Join(dataDir, "portal.token")
	if _, err = d.request(ctx, 20*time.Second, remote+".SelectDevices", func(o opts) []any {
		o["types"] = dbus.MakeVariant(uint32(3)) // клавиатура и мышь
		o["persist_mode"] = dbus.MakeVariant(uint32(2))
		if b, err := os.ReadFile(saved); err == nil && len(b) > 0 {
			o["restore_token"] = dbus.MakeVariant(string(b))
		}
		return []any{d.session, o}
	}); err != nil {
		return err
	}
	if _, err = d.request(ctx, 20*time.Second, "org.freedesktop.portal.ScreenCast.SelectSources", func(o opts) []any {
		o["types"] = dbus.MakeVariant(uint32(1)) // монитор
		return []any{d.session, o}
	}); err != nil {
		return err
	}
	if r, err = d.request(ctx, 3*time.Minute, remote+".Start", func(o opts) []any { return []any{d.session, "", o} }); err != nil {
		return err
	}
	if t, ok := r["restore_token"].Value().(string); ok {
		_ = os.WriteFile(saved, []byte(t), 0o600)
	}
	if n, _ := r["devices"].Value().(uint32); n&3 != 3 {
		return errors.New("нужно разрешить и мышь, и клавиатуру")
	}
	var streams []struct {
		ID    uint32
		Props opts
	}
	if v, ok := r["streams"]; !ok || v.Store(&streams) != nil || len(streams) == 0 {
		return errors.New("в системном окне не выбран экран. Попробуй ещё раз и отметь монитор")
	}
	d.stream = streams[0].ID
	var p, s struct{ A, B int32 }
	if v, ok := streams[0].Props["position"]; ok {
		_ = v.Store(&p)
	}
	if v, ok := streams[0].Props["size"]; !ok || v.Store(&s) != nil || s.A < 1 || s.B < 1 {
		return errors.New("система не сообщила размер экрана")
	}
	d.x, d.y, d.w, d.h = int(p.A), int(p.B), int(s.A), int(s.B)
	// человек может прекратить управление кнопкой системы
	_ = d.c.AddMatchSignal(dbus.WithMatchObjectPath(d.session), dbus.WithMatchInterface("org.freedesktop.portal.Session"), dbus.WithMatchMember("Closed"))
	ch := make(chan *dbus.Signal, 8)
	d.c.Signal(ch)
	go func() {
		for s := range ch {
			if s.Path == d.session && s.Name == "org.freedesktop.portal.Session.Closed" {
				d.ended.Store(true)
			}
		}
	}()
	return nil
}

// request вызывает метод портала и ждёт сигнал с ответом.
func (d *portal) request(ctx context.Context, wait time.Duration, method string, args func(opts) []any) (opts, error) {
	token := "dofamin" + rand.Text()[:10]
	me := strings.ReplaceAll(strings.TrimPrefix(d.c.Names()[0], ":"), ".", "_")
	path := dbus.ObjectPath(string(portalPath) + "/request/" + me + "/" + token)
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface("org.freedesktop.portal.Request")}
	if err := d.c.AddMatchSignal(match...); err != nil {
		return nil, err
	}
	defer d.c.RemoveMatchSignal(match...)
	ch := make(chan *dbus.Signal, 8)
	d.c.Signal(ch)
	defer d.c.RemoveSignal(ch)
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err := d.o.CallWithContext(ctx, method, 0, args(opts{"handle_token": dbus.MakeVariant(token)})...).Err; err != nil {
		return nil, fmt.Errorf("система не дала управление: %w", err)
	}
	for {
		select {
		case s := <-ch:
			if s == nil {
				return nil, errors.New("связь с рабочим столом оборвалась")
			}
			if s.Path != path || len(s.Body) != 2 {
				continue
			}
			code, _ := s.Body[0].(uint32)
			res, _ := s.Body[1].(map[string]dbus.Variant)
			if code != 0 {
				if code == 1 {
					return nil, errors.New("в системном окне не разрешили управление")
				}
				return nil, fmt.Errorf("система не смогла дать управление (%s)", method[strings.LastIndex(method, ".")+1:])
			}
			return res, nil
		case <-ctx.Done():
			return nil, errors.New("не дождался разрешения в системном окне")
		}
	}
}

func (d *portal) do(name string, args ...any) error {
	if d.ended.Load() {
		return errors.New("управление остановлено в системе")
	}
	return d.o.Call(remote+"."+name, 0, append([]any{d.session, opts{}}, args...)...).Err
}

func (d *portal) taken() bool { return d.ended.Load() }

func (d *portal) move(x, y float64) error {
	return d.do("NotifyPointerMotionAbsolute", d.stream, min(x*float64(d.w), float64(d.w-1)), min(y*float64(d.h), float64(d.h-1)))
}

func pressed(down bool) uint32 {
	if down {
		return 1
	}
	return 0
}

func (d *portal) button(b int, down bool) error {
	return d.do("NotifyPointerButton", map[int]int32{1: 0x110, 2: 0x112, 3: 0x111}[b], pressed(down))
}

func (d *portal) wheel(steps int) error {
	one := int32(1)
	if steps < 0 {
		one, steps = -1, -steps
	}
	for ; steps > 0; steps-- {
		if err := d.do("NotifyPointerAxisDiscrete", uint32(0), one); err != nil {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
	return nil
}

func (d *portal) key(code int, down bool) error {
	return d.do("NotifyKeyboardKeycode", int32(code), pressed(down))
}

func (d *portal) text(s string) error {
	if d.kde { // KDE печатает только буквы текущей раскладки, поэтому вставляем через буфер обмена
		k := d.c.Object("org.kde.klipper", "/klipper")
		const api = "org.kde.klipper.klipper."
		var old string
		err := k.Call(api+"getClipboardContents", 0).Store(&old)
		if err == nil {
			if err = k.Call(api+"setClipboardContents", 0, s).Err; err == nil {
				time.Sleep(150 * time.Millisecond)
				err = chord(d, keyCodes["shift"], keyCodes["insert"])
				time.Sleep(400 * time.Millisecond)
				if old != "" {
					_ = k.Call(api+"setClipboardContents", 0, old).Err
				}
				return err
			}
		}
	}
	for _, r := range strings.ReplaceAll(s, "\r", "") {
		if err := errors.Join(d.do("NotifyKeyboardKeysym", int32(keysym(r)), uint32(1)), d.do("NotifyKeyboardKeysym", int32(keysym(r)), uint32(0))); err != nil {
			return err
		}
		time.Sleep(8 * time.Millisecond)
	}
	return nil
}

func (d *portal) canShow() bool { return d.kde }

func (d *portal) window(hide bool) error {
	if d.kde {
		return kwinWindow(d.c, hide)
	}
	if hide { // GNOME: спрятать активное окно, а активно сейчас наше, в нём только что нажали кнопку
		return chord(d, keyCodes["super"], keyCodes["h"])
	}
	return errors.New("вернуть окно может только пользователь")
}

func kwinWindow(c *dbus.Conn, hide bool) error {
	p := filepath.Join(dataDir, "window.js")
	js := fmt.Sprintf(`const l = workspace.windowList ? workspace.windowList() : workspace.clientList();
for (const w of l) if (String(w.resourceClass).includes(%q) || String(w.resourceName).includes(%q)) {
  w.minimized = %v;
  if (!%v) { if (workspace.windowList) workspace.activeWindow = w; else workspace.activeClient = w; }
}`, windowClass, windowClass, hide, hide)
	if err := os.WriteFile(p, []byte(js), 0o600); err != nil {
		return err
	}
	const plugin = "dofamin-window"
	o := c.Object("org.kde.KWin", "/Scripting")
	_ = o.Call("org.kde.kwin.Scripting.unloadScript", 0, plugin).Err
	var id int32
	if err := o.Call("org.kde.kwin.Scripting.loadScript", 0, p, plugin).Store(&id); err != nil {
		return err
	}
	var err error
	for _, path := range []string{fmt.Sprintf("/Scripting/Script%d", id), fmt.Sprintf("/%d", id)} { // Plasma 6 и 5
		if err = c.Object("org.kde.KWin", dbus.ObjectPath(path)).Call("org.kde.kwin.Script.run", 0).Err; err == nil {
			break
		}
	}
	time.Sleep(150 * time.Millisecond)
	_ = o.Call("org.kde.kwin.Scripting.unloadScript", 0, plugin).Err
	return err
}

func (d *portal) close() {
	if d.session != "" {
		_ = d.c.Object(portalName, d.session).Call("org.freedesktop.portal.Session.Close", 0).Err
	}
	d.c.Close()
}

func (d *portal) shot(ctx context.Context) (image.Image, error) {
	if d.kde {
		if im, err := d.kwinShot(ctx); err == nil {
			return im, nil
		}
		if im, err := d.spectacle(ctx); err == nil {
			return im, nil
		}
	}
	r, err := d.request(ctx, time.Minute, "org.freedesktop.portal.Screenshot.Screenshot", func(o opts) []any {
		o["interactive"] = dbus.MakeVariant(false)
		return []any{"", o}
	})
	if err != nil {
		return nil, err
	}
	s, _ := r["uri"].Value().(string)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "file" {
		return nil, errors.New("система не отдала снимок")
	}
	defer os.Remove(u.Path) // это наш временный снимок
	return d.load(u.Path)
}

// kwinShot берёт снимок прямо у KDE. Доступ даёт строка в ярлыке, который ставит install.sh.
func (d *portal) kwinShot(ctx context.Context) (image.Image, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	type part struct {
		b   []byte
		err error
	}
	ch := make(chan part, 1)
	go func() {
		_ = r.SetReadDeadline(time.Now().Add(10 * time.Second))
		b, err := io.ReadAll(io.LimitReader(r, 400<<20))
		ch <- part{b, err}
	}()
	var info opts
	err = d.c.Object("org.kde.KWin", "/org/kde/KWin/ScreenShot2").CallWithContext(ctx, "org.kde.KWin.ScreenShot2.CaptureArea", 0,
		int32(d.x), int32(d.y), uint32(d.w), uint32(d.h), opts{"include-cursor": dbus.MakeVariant(true)}, dbus.UnixFD(w.Fd())).Store(&info)
	w.Close()
	p := <-ch
	if err != nil {
		return nil, err
	}
	if p.err != nil {
		return nil, p.err
	}
	n := func(k string) int { v, _ := info[k].Value().(uint32); return int(v) }
	W, H, stride, f := n("width"), n("height"), n("stride"), n("format")
	if W < 1 || H < 1 || W > 20000 || H > 20000 || stride < W*4 || len(p.b) < stride*H {
		return nil, errors.New("неполный снимок")
	}
	im := image.NewRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		src, dst := p.b[y*stride:y*stride+W*4], im.Pix[y*im.Stride:(y+1)*im.Stride]
		switch f {
		case 4, 5, 6: // QImage RGB32 и ARGB32
			bgrx(dst, src)
		case 16, 17, 18: // RGBX8888 и RGBA8888
			copy(dst, src)
		default:
			return nil, fmt.Errorf("незнакомый формат снимка %d", f)
		}
	}
	return im, nil
}

func (d *portal) spectacle(ctx context.Context) (image.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p := filepath.Join(dataDir, "screen.png")
	_ = os.Remove(p)
	defer os.Remove(p)
	c := exec.CommandContext(ctx, "spectacle", "-b", "-n", "-p", "-f", "-o", p)
	background(c)
	if err := c.Run(); err != nil {
		return nil, err
	}
	return d.load(p)
}

// load читает снимок всего рабочего стола и вырезает из него наш монитор.
func (d *portal) load(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := im.Bounds()
	if r := float64(b.Dx()*d.h) / float64(b.Dy()*d.w); r > 0.98 && r < 1.02 { // один монитор
		return im, nil
	}
	part := image.Rect(d.x, d.y, d.x+d.w, d.y+d.h).Add(b.Min)
	if !part.In(b) {
		return nil, errors.New("не понял, где на снимке нужный монитор")
	}
	out := image.NewRGBA(image.Rect(0, 0, d.w, d.h))
	draw.Draw(out, out.Bounds(), im, part.Min, draw.Src)
	return out, nil
}

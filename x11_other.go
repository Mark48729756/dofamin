//go:build !windows

package main

import (
	"context"
	"errors"
	"image"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xinerama"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

func init() { xgb.Logger.SetOutput(io.Discard) }

type x11 struct {
	c          *xgb.Conn
	root       xproto.Window
	depth      byte
	area       image.Rectangle
	px, py     int // куда мы сами поставили указатель
	moved      bool
	hiddenWins []xproto.Window
	ownEsc     atomic.Int64 // когда Esc нажали мы сами
}

func openX11() (Desk, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return nil, errors.New("не смог подключиться к экрану X11: " + err.Error())
	}
	if err = xtest.Init(c); err != nil {
		c.Close()
		return nil, errors.New("эта графическая система не даёт управлять мышью (нет XTEST)")
	}
	sc := xproto.Setup(c).DefaultScreen(c)
	d := &x11{c: c, root: sc.Root, depth: sc.RootDepth, area: image.Rect(0, 0, int(sc.WidthInPixels), int(sc.HeightInPixels))}
	if g, err := xproto.GetGeometry(c, xproto.Drawable(sc.Root)).Reply(); err == nil {
		d.area = image.Rect(0, 0, int(g.Width), int(g.Height))
	}
	// несколько мониторов: работаем на том, где сейчас указатель
	if xinerama.Init(c) == nil {
		p, e1 := xproto.QueryPointer(c, d.root).Reply()
		q, e2 := xinerama.QueryScreens(c).Reply()
		if e1 == nil && e2 == nil {
			for _, s := range q.ScreenInfo {
				r := image.Rect(int(s.XOrg), int(s.YOrg), int(s.XOrg)+int(s.Width), int(s.YOrg)+int(s.Height))
				if image.Pt(int(p.RootX), int(p.RootY)).In(r) {
					d.area = r
				}
			}
		}
	}
	return d, nil
}

func (d *x11) close() { d.c.Close() }

func (d *x11) shot(context.Context) (image.Image, error) {
	w, h := d.area.Dx(), d.area.Dy()
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 256 { // частями, чтобы не держать один огромный ответ
		n := min(256, h-y)
		r, err := xproto.GetImage(d.c, xproto.ImageFormatZPixmap, xproto.Drawable(d.root), int16(d.area.Min.X), int16(d.area.Min.Y+y), uint16(w), uint16(n), 0xffffffff).Reply()
		if err != nil {
			return nil, err
		}
		if len(r.Data) < w*n*4 {
			return nil, errors.New("необычный формат экрана")
		}
		bgrx(im.Pix[im.PixOffset(0, y):], r.Data[:w*n*4])
	}
	return im, nil
}

func bgrx(dst, src []byte) {
	for i := 0; i+3 < len(src); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
	}
}

func (d *x11) fake(t, detail byte, x, y int) error {
	return xtest.FakeInputChecked(d.c, t, detail, 0, d.root, int16(x), int16(y), 0).Check()
}

func (d *x11) move(x, y float64) error {
	px := d.area.Min.X + min(int(x*float64(d.area.Dx())), d.area.Dx()-1)
	py := d.area.Min.Y + min(int(y*float64(d.area.Dy())), d.area.Dy()-1)
	d.px, d.py, d.moved = px, py, true
	return d.fake(xproto.MotionNotify, 0, px, py)
}

func (d *x11) taken() bool {
	if !d.moved {
		return false
	}
	p, err := xproto.QueryPointer(d.c, d.root).Reply()
	if err != nil {
		return false
	}
	dx, dy := int(p.RootX)-d.px, int(p.RootY)-d.py
	return dx*dx+dy*dy > 30*30
}

func (d *x11) button(b int, down bool) error {
	t := byte(xproto.ButtonRelease)
	if down {
		t = xproto.ButtonPress
	}
	return d.fake(t, byte(b), 0, 0)
}

func (d *x11) wheel(steps int) error {
	b := 5
	if steps < 0 {
		b, steps = 4, -steps
	}
	for ; steps > 0; steps-- {
		if err := errors.Join(d.button(b, true), d.button(b, false)); err != nil {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
	return nil
}

func (d *x11) key(code int, down bool) error {
	if code == keyCodes["esc"] {
		d.ownEsc.Store(time.Now().UnixMilli())
	}
	t := byte(xproto.KeyRelease)
	if down {
		t = xproto.KeyPress
	}
	return d.fake(t, byte(code+8), 0, 0) // в X11 коды evdev сдвинуты на 8
}

func keysym(r rune) uint32 {
	switch {
	case r == '\n': // для Wayland
		return 0xff0d
	case r == '\t':
		return 0xff09
	case r >= 0x20 && r < 0x7f || r >= 0xa0 && r <= 0xff:
		return uint32(r)
	}
	return 0x01000000 | uint32(r)
}

// text временно вешает нужные буквы на свободные клавиши: так русский и английский печатаются при любой раскладке.
func (d *x11) text(s string) error {
	su := xproto.Setup(d.c)
	first := su.MinKeycode
	m, err := xproto.GetKeyboardMapping(d.c, first, byte(int(su.MaxKeycode)-int(first)+1)).Reply()
	if err != nil {
		return err
	}
	per := int(m.KeysymsPerKeycode)
	var free []byte
	for i := 0; i*per < len(m.Keysyms); i++ {
		empty := true
		for _, k := range m.Keysyms[i*per : (i+1)*per] {
			empty = empty && k == 0
		}
		if empty && int(first)+i > 8 {
			free = append(free, byte(first)+byte(i))
		}
	}
	if len(free) == 0 {
		return errors.New("нет свободных клавиш для ввода текста")
	}
	if len(free) > 24 {
		free = free[len(free)-24:]
	}
	set := func(code byte, k uint32) error {
		l := make([]xproto.Keysym, per)
		if k != 0 {
			for i := range l {
				l[i] = xproto.Keysym(k)
			}
		}
		return xproto.ChangeKeyboardMappingChecked(d.c, 1, xproto.Keycode(code), byte(per), l).Check()
	}
	defer func() {
		time.Sleep(250 * time.Millisecond) // пусть программы успеют дочитать нажатия по старой таблице
		for _, c := range free {
			_ = set(c, 0)
		}
	}()
	real := map[rune]byte{'\n': byte(keyCodes["enter"] + 8), '\t': byte(keyCodes["tab"] + 8)} // настоящие клавиши
	rs := []rune(strings.ReplaceAll(s, "\r", ""))
	for len(rs) > 0 {
		codes := map[rune]byte{}
		n := 0
		for ; n < len(rs); n++ {
			if codes[rs[n]] != 0 || real[rs[n]] != 0 {
				continue
			}
			if len(codes) == len(free) {
				break
			}
			codes[rs[n]] = free[len(codes)]
		}
		for r, c := range codes {
			if err := set(c, keysym(r)); err != nil {
				return err
			}
		}
		time.Sleep(200 * time.Millisecond)
		for _, r := range rs[:n] {
			c := codes[r] + real[r] // одно из двух всегда ноль
			if err := errors.Join(d.fake(xproto.KeyPress, c, 0, 0), d.fake(xproto.KeyRelease, c, 0, 0)); err != nil {
				return err
			}
			time.Sleep(8 * time.Millisecond)
		}
		rs = rs[n:]
		if len(rs) > 0 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	return nil
}

func (d *x11) canShow() bool { return true }

func (d *x11) atom(n string) xproto.Atom {
	if r, err := xproto.InternAtom(d.c, false, uint16(len(n)), n).Reply(); err == nil {
		return r.Atom
	}
	return 0
}

func (d *x11) message(w xproto.Window, t xproto.Atom, data ...uint32) {
	for len(data) < 5 {
		data = append(data, 0)
	}
	e := xproto.ClientMessageEvent{Format: 32, Window: w, Type: t, Data: xproto.ClientMessageDataUnionData32New(data)}
	_ = xproto.SendEventChecked(d.c, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(e.Bytes())).Check()
}

func (d *x11) window(hide bool) error {
	if !hide {
		for _, w := range d.hiddenWins {
			_ = xproto.MapWindowChecked(d.c, w).Check()
			d.message(w, d.atom("_NET_ACTIVE_WINDOW"), 2)
		}
		d.hiddenWins = nil
		return nil
	}
	r, err := xproto.GetProperty(d.c, false, d.root, d.atom("_NET_CLIENT_LIST"), xproto.AtomWindow, 0, 4096).Reply()
	if err != nil {
		return err
	}
	for i := 0; i+3 < len(r.Value); i += 4 {
		w := xproto.Window(xgb.Get32(r.Value[i:]))
		c, err := xproto.GetProperty(d.c, false, w, xproto.AtomWmClass, xproto.AtomString, 0, 256).Reply()
		if err == nil && strings.Contains(string(c.Value), windowClass) {
			d.message(w, d.atom("WM_CHANGE_STATE"), 3)
			d.hiddenWins = append(d.hiddenWins, w)
		}
	}
	if len(d.hiddenWins) == 0 {
		return errors.New("окно не найдено")
	}
	return nil
}

func (d *x11) escaped() bool {
	r, err := xproto.QueryKeymap(d.c).Reply()
	return err == nil && len(r.Keys) == 32 && r.Keys[1]&2 != 0 && time.Now().UnixMilli()-d.ownEsc.Load() > 500 // код Esc в X11 всегда 9
}

func (d *x11) prop(w xproto.Window, name string, t xproto.Atom) []byte {
	r, err := xproto.GetProperty(d.c, false, w, d.atom(name), t, 0, 4096).Reply()
	if err != nil {
		return nil
	}
	return r.Value
}

type x11win struct {
	id          xproto.Window
	title, name string
}

// list: обычные окна, без панелей и без самого Дофамина.
func (d *x11) list() (l []x11win) {
	v := d.prop(d.root, "_NET_CLIENT_LIST", xproto.AtomWindow)
	skip := uint32(d.atom("_NET_WM_STATE_SKIP_TASKBAR"))
next:
	for i := 0; i+3 < len(v); i += 4 {
		w := xproto.Window(xgb.Get32(v[i:]))
		st := d.prop(w, "_NET_WM_STATE", xproto.AtomAtom)
		for j := 0; j+3 < len(st); j += 4 {
			if xgb.Get32(st[j:]) == skip {
				continue next
			}
		}
		class := string(d.prop(w, "WM_CLASS", xproto.AtomString))
		title := string(d.prop(w, "_NET_WM_NAME", d.atom("UTF8_STRING")))
		if title == "" {
			title = string(d.prop(w, "WM_NAME", xproto.AtomString))
		}
		if title != "" && !strings.Contains(class, windowClass) {
			l = append(l, x11win{w, title, strings.Trim(strings.ReplaceAll(class, "\x00", " "), " ")})
		}
	}
	return
}

func (d *x11) windows() (active string, all []string) {
	a := d.prop(d.root, "_NET_ACTIVE_WINDOW", xproto.AtomWindow)
	for _, w := range d.list() {
		all = append(all, w.title)
		if len(a) >= 4 && xproto.Window(xgb.Get32(a)) == w.id {
			active = w.title
		}
	}
	return
}

func (d *x11) focus(name string) bool {
	best, score := xproto.Window(0), 24 // слабое сходство не считается
	for _, w := range d.list() {
		if p := matchApp(name, append(strings.Fields(w.name), w.title)); p > score {
			best, score = w.id, p
		}
	}
	if best == 0 {
		return false
	}
	d.message(best, d.atom("_NET_ACTIVE_WINDOW"), 2)
	return true
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoubles(t *testing.T) {
	if g := doubles("class A:\n    def x(self):\n        pass\n\n    def y(self):\n        pass\n\n    def x(self):\n        return 1\n"); !strings.Contains(g, "A.x (строки 2 и 8)") {
		t.Error(g)
	}
	for _, ok := range []string{"class A:\n    def x(self): pass\nclass B:\n    def x(self): pass\n", "class A:\n    @property\n    def x(self): pass\n    @x.setter\n    def x(self, v): pass\n",
		"def a():\n    def h(): pass\ndef b():\n    def h(): pass\n", "try:\n    import x\n    def f(): pass\nexcept ImportError:\n    def f(): pass\n"} {
		if g := doubles(ok); g != "" {
			t.Errorf("%q: %s", ok, g)
		}
	}
}

func TestSpinning(t *testing.T) {
	if !spinning(strings.Repeat(`    x = compute(a, b)\n    y = compute(b, a)\n`, 90)) {
		t.Error("круг не замечен")
	}
	var b strings.Builder
	for i := range 300 {
		b.WriteString("    self.assertEqual(f(" + strings.Repeat("9", i%7+1) + "), " + string(rune('a'+i%26)) + ")\\n")
	}
	if spinning(b.String()) {
		t.Error("обычный код принят за круг")
	}
}

func TestTrimBase(t *testing.T) {
	d := filepath.Join(t.TempDir(), "игра")
	_ = os.MkdirAll(filepath.Join(d, "lib"), 0o755)
	_ = os.WriteFile(filepath.Join(d, "main.py"), []byte("x"), 0o600)
	s := &Session{Dir: d}
	for in, want := range map[string]string{"игра/main.py": "main.py", "main.py": "main.py", "игра": "", "lib/a.py": "lib/a.py", "игра/new.py": "new.py", "./игра/lib": "lib"} {
		p, err := s.resolve(in)
		root, _ := s.resolve("")
		if err != nil {
			t.Fatal(in, err)
		}
		root, _ = filepath.EvalSymlinks(root)
		if p != filepath.Join(root, filepath.FromSlash(want)) {
			t.Errorf("%s: %s", in, p)
		}
	}
	_ = os.MkdirAll(filepath.Join(d, "игра"), 0o755)
	if p, _ := s.resolve("игра/new.py"); !strings.HasSuffix(filepath.ToSlash(p), "игра/игра/new.py") {
		t.Error("настоящую папку трогать нельзя:", p)
	}
}

func TestModule(t *testing.T) {
	d := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d, "bank", "core"), 0o755)
	for _, f := range []string{"bank/__init__.py", "bank/core/__init__.py", "bank/core/a.py", "bank/b.py", "main.py"} {
		_ = os.WriteFile(filepath.Join(d, f), []byte(""), 0o600)
	}
	for in, want := range map[string]string{"bank/core/a.py": "bank.core.a", "bank/b.py": "bank.b", "main.py": ""} {
		root, mod := module(filepath.Join(d, in), d)
		if mod != want || want != "" && root != d {
			t.Errorf("%s: %s %s", in, root, mod)
		}
	}
}

func TestAgain(t *testing.T) {
	s := &Session{}
	if s.again("a", "1", "2") != "" || s.again("a", "2", "3") != "" || s.again("b", "x", "1") != "" {
		t.Error("новое содержимое это не круг")
	}
	if s.again("a", "3", "1") == "" || !s.ponder {
		t.Error("возврат к старому не замечен")
	}
}

func TestHarmless(t *testing.T) {
	d := t.TempDir()
	s := &Session{Dir: d}
	put := func(n, x string) { _ = os.WriteFile(filepath.Join(d, n), []byte(x), 0o600) }
	put("_check.py", "import os\nopen('tmp.json','w')\nos.remove('tmp.json')\n")
	put("bad.py", "import os\nos.remove('main.py')\n")
	put("bad2.py", "import os\nos.remove('/etc/passwd')\n")
	put("main.py", "x")
	for cmd, ask := range map[string]bool{`python -c "print(10 / 2)"`: false, "python _check.py": false, "python bad.py": true, "python bad2.py": true, "cat /etc/passwd": true, "rm -rf /": true, "rm x": true} {
		if why, _ := s.why(cmd); (why != "") != ask {
			t.Errorf("%s: %q", cmd, why)
		}
	}
}

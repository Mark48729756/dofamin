package main

import (
	"strings"
	"testing"
)

func TestWho(t *testing.T) {
	dataDir = t.TempDir()
	old := prefs
	defer func() { prefs = old }()
	n, l, bad := "  Марк\n Второй ", "en", "xx"
	if setWho(&n, &l) != nil || getPrefs().Name != "Марк Второй" || setWho(nil, &bad) == nil || getPrefs().Lang != "en" {
		t.Fatal(getPrefs())
	}
	if x := (&Session{}).system(); !strings.Contains(x, "зовут Марк Второй") || !strings.Contains(x, "по-английски") {
		t.Fatal(x)
	}
	a := "люблю Go"
	if setPrefs(&a, nil, nil) != nil || getPrefs().Name != "Марк Второй" {
		t.Fatal("имя потерялось")
	}
}

package main

import "testing"

func init() { titlesOn = false }

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{"«Змейка на pygame»": "Змейка на pygame", "**Название:** Ошибка в коде.": "Ошибка в коде", "\"рецепт борща\"\nещё": "Рецепт борща", "Да": "",
		"Вот название, которое я придумал для этого разговора о том, как готовить": "", "Книга «Дюна»": "Книга «Дюна»", "": ""} {
		if g := cleanTitle(in); g != want {
			t.Errorf("%q: %q, а нужно %q", in, g, want)
		}
	}
}

func TestTalk(t *testing.T) {
	s := &Session{Draft: true, Items: []*Item{{Kind: "user", Text: "привет"}, {Kind: "text", Text: "Привет!"}}}
	if _, ok := s.talk(); ok {
		t.Error("после одного «привет» называть рано")
	}
	s.Items = append(s.Items, &Item{Kind: "user", Text: "как сварить борщ на троих?"})
	if _, ok := s.talk(); !ok {
		t.Error("тема уже есть")
	}
	s.rename("Моё", nil)
	if _, ok := s.talk(); ok || s.Title != "Моё" {
		t.Error("своё название нельзя трогать")
	}
}

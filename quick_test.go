package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Модель иногда говорит всё в мыслях и замолкает: приложение должно сразу спросить ещё раз, уже без раздумья.
func TestThoughtOnly(t *testing.T) {
	var got []bool
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			fmt.Fprint(w, `{}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		think := strings.Contains(string(b), `"enable_thinking":true`)
		got = append(got, think)
		d := `{"content":"Всё сделал."}`
		if think {
			d = `{"reasoning_content":"Проверю, что работает."}`
		}
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":%s,\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", d)
	}))
	defer m.Close()
	setup(Config{URL: m.URL})
	for _, dir := range []string{"", t.TempDir()} {
		got = nil
		s, _ := store.create(dir)
		s.Effort = "high"
		if err := s.start("объясни, почему небо голубое, а закат красный", nil, -1); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 200; i++ {
			time.Sleep(10 * time.Millisecond)
			s.mu.Lock()
			run := s.cancel != nil
			s.mu.Unlock()
			if !run {
				break
			}
		}
		last := s.Items[len(s.Items)-1]
		if last.Kind != "text" || last.Text != "Всё сделал." || len(got) != 2 || !got[0] || got[1] {
			t.Errorf("папка %q: %s %q, раздумье %v", dir, last.Kind, last.Text, got)
		}
	}
}

func TestPromised(t *testing.T) {
	for in, want := range map[string]bool{"Пишу `calc.py` с функцией `evaluate`.": true, "Понял. Сейчас создам файл:": true, "Проверю.": true, "Let me check the file.": true,
		"Готово, файл написан, тесты проходят.": false, "Привет! Чем помочь?": false, "Проверил, всё работает.": false, "Исправил ошибку. Если хочешь, добавлю тесты?": false} {
		if promised(in) != want {
			t.Error(in)
		}
	}
}

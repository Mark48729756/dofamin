package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Название чата придумывает модель, когда первый ответ готов. До этого в списке стоит начало сообщения.

var (
	titleMu   sync.Mutex
	titleStop context.CancelFunc // новое сообщение важнее названия
)

func hushTitle() {
	titleMu.Lock()
	defer titleMu.Unlock()
	if titleStop != nil {
		titleStop()
		titleStop = nil
	}
}

var titlesOn = true // тесты выключают, чтобы считать только свои запросы

var titleLead = regexp.MustCompile(`(?i)^(?:название(?: чата| разговора)?|тема|title|chat title)\s*[:—-]\s*`)

// cleanTitle приводит ответ модели к виду названия; пусто, если это не название.
func cleanTitle(t string) string {
	t, _, _ = strings.Cut(strings.TrimSpace(clean(t)), "\n")
	t = strings.Trim(t, " *#`_\"“”")
	t = strings.Trim(titleLead.ReplaceAllString(t, ""), " *#`_\"“”")
	if in, ok := strings.CutPrefix(t, "«"); ok && strings.HasSuffix(in, "»") && !strings.ContainsAny(strings.TrimSuffix(in, "»"), "«»") {
		t = strings.TrimSuffix(in, "»")
	}
	t = strings.TrimRight(t, " .,:;…")
	if n := len([]rune(t)); n < 3 || n > 60 || len(strings.Fields(t)) > 8 {
		return ""
	}
	r := []rune(t)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// talk собирает начало разговора; ok=false, если говорить пока не о чем.
func (s *Session) talk() (text string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Draft || s.gone || s.cancel != nil {
		return "", false
	}
	var b strings.Builder
	asked, users := 0, 0
	for _, it := range s.Items {
		switch {
		case it.Kind == "user":
			users++
			asked += len([]rune(it.Text))
			b.WriteString("Человек: " + clip(it.Text, 500) + "\n")
			for _, f := range it.Files {
				b.WriteString("(файл " + f + ")\n")
			}
		case it.Kind == "text" && it.Text != "":
			b.WriteString("Ответ: " + clip(it.Text, 400) + "\n")
		}
		if b.Len() > 4000 {
			break
		}
	}
	return b.String(), users > 0 && (asked >= 12 || users > 2) // после одного «привет» называть нечего
}

func (s *Session) entitle() {
	text, ok := s.talk()
	if !ok || !titlesOn || getState().Status != "ready" {
		return
	}
	hushTitle()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	titleMu.Lock()
	titleStop = cancel
	titleMu.Unlock()
	lang := "на языке человека"
	if getPrefs().Lang == "en" {
		lang = "по-английски, если человек не пишет на другом языке"
	}
	b, _ := json.Marshal(map[string]any{
		"messages": []map[string]string{
			{"role": "system", "content": "Ты придумываешь короткие названия для чатов."},
			{"role": "user", "content": text + "\nПридумай название этому разговору: от двух до пяти слов, " + lang + ", о сути дела. Без кавычек и точки. Напиши только название."},
		},
		"max_tokens": 32, "temperature": 0.3, "top_p": 0.9,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	r, err := ask(ctx, http.DefaultClient, "POST", "/v1/chat/completions", bytes.NewReader(b))
	if err != nil {
		return
	}
	defer r.Body.Close()
	var a struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if r.StatusCode != 200 || json.Unmarshal([]byte(readAllLimit(r.Body, 1<<16)), &a) != nil || len(a.Choices) == 0 {
		return
	}
	t := cleanTitle(a.Choices[0].Message.Content)
	if t == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Draft || s.gone { // человек успел назвать сам
		return
	}
	s.Title, s.Draft = t, false
	s.save()
	s.sendHead()
}

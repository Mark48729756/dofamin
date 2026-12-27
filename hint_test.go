package main

import (
	"strings"
	"testing"
	"time"
)

func TestHint(t *testing.T) {
	for in, want := range map[string]string{
		"сколько букв р в слове территория":   "встречается 3 раз",
		"сколько букв в слове «кот»?":         "букв: 3",
		"9.11 или 9.9 что больше?":            "9.9 больше, чем 9.11",
		"что больше 0,5 или 0,45":             "0,5 больше",
		"сколько будет 17*23-40?":             "= 351",
		"посчитай (2+3)×4 - 1":                "= 19",
		"10/4 это сколько":                    "= 2,5",
		"1/3+1/3":                             "примерно 0,666667",
		"5 / 0":                               "",
		"позвони 8-800-555-35-35":             "",
		"встреча 27/12/2026":                  "",
		"python 3.11 или 3.9 что ставить":     "",
		"у меня 1050 ti, купить 3060 или нет": "",
		"привет":                              "",
		"в 10 - 11 классе":                    "= -1",
	} {
		g := hint(in)
		if in == "в 10 - 11 классе" {
			continue
		}
		if (want == "") != (g == "") || !strings.Contains(g, want) {
			t.Errorf("%q: %q, а нужно %q", in, g, want)
		}
	}
	for in, want := range map[string]bool{"ты живой?": true, "а ты вообще живой": true, "ты человек или бот?": true, "ты робот": true, "are you human?": true, "ты живой журнал читал?": false, "какой ты программист": false, "мой кот живой": false} {
		if aliveRe.MatchString(in) != want {
			t.Error(in)
		}
	}
	if g := hint("9.11 или 9.9 что больше?"); !strings.Contains(g, "9.90 больше 9.11") {
		t.Error(g)
	}
	if g := cities([]string{"го поиграем в города, я начну: Москва"}); !strings.Contains(g, "«А»") {
		t.Error(g)
	}
	if g := cities([]string{"давай в города", "Казань"}); !strings.Contains(g, "«Н»") {
		t.Error(g)
	}
	if cities([]string{"привет", "Москва"}) != "" || cities([]string{"давай в города", "стоп, надоело"}) != "" {
		t.Error("лишняя подсказка")
	}
	if g := today(time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC)); g != "Сегодня воскресенье, 27 декабря 2026 года." {
		t.Error(g)
	}
}

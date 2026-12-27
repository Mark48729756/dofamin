package main

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

// Маленькая модель плохо считает буквы, сравнивает дроби и не знает, какой сегодня день.
// Это приложение считает само и подсказывает ей перед ответом.

var (
	weekdays = []string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}
	months   = []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

	letterRe = regexp.MustCompile(`(?i)сколько\s+(?:раз\s+)?(?:встречается\s+)?(?:букв[аыу]?|раз\s+букв[аыу])\s+[«"']?(\p{L})[»"']?\s+(?:встречается\s+)?в\s+(?:слов[еа]\s+)?[«"']?(\p{L}[\p{L}-]*)`)
	lettersR = regexp.MustCompile(`(?i)сколько\s+(?:всего\s+)?букв\s+в\s+слов[еа]\s+[«"']?(\p{L}[\p{L}-]*)`)
	compare  = regexp.MustCompile(`(?i)(?:^|[^\d.,/])(\d{1,12}[.,]\d{1,12}|\d{1,12})\s+(?:или|or)\s+(\d{1,12}[.,]\d{1,12}|\d{1,12})(?:[^\d.,/]|[.,]?$|[.,]\s)`)
	bigger   = regexp.MustCompile(`(?i)больше|меньше|bigger|larger|smaller|greater|less`)
	sumRe    = regexp.MustCompile(`[\d(][\d\s.,()+*/×÷:−–-]*[\d)]`)
	trickRe  = regexp.MustCompile(`(?i)\d.*\d|сколько|скольк|во сколько|тяжелее|легче|быстрее|старше|младше|выше|ниже|дороже|дешевле|загадк|задач|логик|вероятн|процент|следующее число|how many|how much|riddle|puzzle|\b(один|одна|два|две|три|четыре|пять|шесть|семь|восемь|девять|десять)\b`)
)

func today(t time.Time) string {
	return fmt.Sprintf("Сегодня %s, %d %s %d года.", weekdays[t.Weekday()], t.Day(), months[t.Month()-1], t.Year())
}

// calc считает выражение из чисел, скобок и четырёх действий.
type calc struct {
	s []rune
	i int
}

func (c *calc) peek() rune {
	for c.i < len(c.s) && c.s[c.i] == ' ' {
		c.i++
	}
	if c.i < len(c.s) {
		return c.s[c.i]
	}
	return 0
}

func (c *calc) sum(deep int) *big.Rat {
	v := c.mul(deep)
	for v != nil && (c.peek() == '+' || c.peek() == '-') {
		op := c.s[c.i]
		c.i++
		w := c.mul(deep)
		if w == nil {
			return nil
		}
		if op == '-' {
			w.Neg(w)
		}
		v.Add(v, w)
	}
	return v
}

func (c *calc) mul(deep int) *big.Rat {
	v := c.atom(deep)
	for v != nil && (c.peek() == '*' || c.peek() == '/') {
		op := c.s[c.i]
		c.i++
		w := c.atom(deep)
		if w == nil || op == '/' && w.Sign() == 0 {
			return nil
		}
		if op == '/' {
			w.Inv(w)
		}
		v.Mul(v, w)
	}
	return v
}

func (c *calc) atom(deep int) *big.Rat {
	if deep > 30 {
		return nil
	}
	if c.peek() == '(' {
		c.i++
		v := c.sum(deep + 1)
		if v == nil || c.peek() != ')' {
			return nil
		}
		c.i++
		return v
	}
	if c.peek() == '-' {
		c.i++
		if v := c.atom(deep + 1); v != nil {
			return v.Neg(v)
		}
		return nil
	}
	from := c.i
	for c.i < len(c.s) && (c.s[c.i] >= '0' && c.s[c.i] <= '9' || c.s[c.i] == '.') {
		c.i++
	}
	if from == c.i {
		return nil
	}
	v, ok := new(big.Rat).SetString(string(c.s[from:c.i]))
	if !ok {
		return nil
	}
	return v
}

func number(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	t := strings.TrimRight(r.FloatString(6), "0")
	if x, ok := new(big.Rat).SetString(t); !ok || x.Cmp(r) != 0 {
		return "примерно " + strings.ReplaceAll(t, ".", ",")
	}
	return strings.ReplaceAll(t, ".", ",")
}

var mathSigns = strings.NewReplacer("×", "*", "÷", "/", ":", "/", "−", "-", "–", "-", ",", ".")

// hint: что приложение посчитало по сообщению человека; пусто, если считать нечего.
func hint(t string) string {
	if len([]rune(t)) > 300 {
		return ""
	}
	if m := letterRe.FindStringSubmatch(t); m != nil {
		return fmt.Sprintf("буква «%s» в слове «%s» встречается %d раз", m[1], m[2], strings.Count(strings.ToLower(m[2]), strings.ToLower(m[1])))
	}
	if m := lettersR.FindStringSubmatch(t); m != nil {
		return fmt.Sprintf("в слове «%s» букв: %d", m[1], len([]rune(strings.ReplaceAll(m[1], "-", ""))))
	}
	if m := compare.FindStringSubmatch(t); m != nil && bigger.MatchString(t) {
		a, ok1 := new(big.Rat).SetString(strings.ReplaceAll(m[1], ",", "."))
		b, ok2 := new(big.Rat).SetString(strings.ReplaceAll(m[2], ",", "."))
		if ok1 && ok2 {
			switch a.Cmp(b) {
			case 0:
				return m[1] + " и " + m[2] + " равны"
			case 1:
				return "как числа " + m[1] + " больше, чем " + m[2] + same(m[1], m[2])
			default:
				return "как числа " + m[2] + " больше, чем " + m[1] + same(m[2], m[1])
			}
		}
	}
	for _, x := range sumRe.FindAllString(t, 5) {
		x = strings.TrimSpace(x)
		if !strings.ContainsAny(x, "+*/×÷") { // минус сам по себе бывает и в «10 - 11 класс»
			continue // телефон, дата или просто число
		}
		if regexp.MustCompile(`\d\s+\d|\d+/\d+/\d+`).MatchString(x) || len(x) > 120 {
			continue
		}
		c := &calc{s: []rune(mathSigns.Replace(x))}
		if v := c.sum(0); v != nil && c.peek() == 0 {
			return x + " = " + number(v)
		}
	}
	return ""
}

// same поясняет сравнение дробей: 9.9 это 9.90, поэтому больше, чем 9.11.
func same(a, b string) string {
	f := func(x string) string { _, y, _ := strings.Cut(strings.ReplaceAll(x, ",", "."), "."); return y }
	n := max(len(f(a)), len(f(b)))
	if len(f(a)) == len(f(b)) || n > 6 {
		return ""
	}
	pad := func(x string) string {
		if !strings.ContainsAny(x, ".,") {
			x += "."
		}
		return x + strings.Repeat("0", n-len(f(x)))
	}
	return ", потому что " + pad(a) + " больше " + pad(b)
}

// aliveRe: спрашивают, живой ли он. Маленькая модель иногда отвечает «живой», а врать об этом нельзя.
var aliveRe = regexp.MustCompile(`(?i)(^|\s)(ты|вы)\s+(?:вообще\s+|правда\s+|реально\s+|точно\s+|что,?\s+)?(живой|живая|человек|настоящий|реальный|робот|бот|программа|ии)(\s+или\s+\S+)?\s*[?!)]*\s*$|are you (alive|human|real|a (robot|bot|person))`)

var cityRe = regexp.MustCompile(`(?i)(игра|поигра|сыгра|го|давай).{0,20}\sв\s+города`)

// cities: в игре в города подсказывает, на какую букву ходить. said это реплики человека, последняя в конце.
func cities(said []string) string {
	on := false
	for _, t := range said {
		on = on || cityRe.MatchString(t)
	}
	if !on || len(said) == 0 {
		return ""
	}
	f := strings.FieldsFunc(said[len(said)-1], func(r rune) bool { return strings.ContainsRune(" ,.!?;:«»\"\n", r) })
	if len(f) == 0 || len(f) > 12 {
		return ""
	}
	w := []rune(f[len(f)-1])
	if len(w) < 3 || strings.ToUpper(string(w[:1])) != string(w[:1]) || strings.EqualFold(string(w), "города") {
		return ""
	}
	for i := len(w) - 1; i > 0; i-- {
		if !strings.ContainsRune("ьъыЬЪЫ", w[i]) {
			return fmt.Sprintf("игра в города: человек назвал «%s», твой ход, назови настоящий город на букву «%s», которого ещё не было. Букву для человека не называй", string(w), strings.ToUpper(string(w[i])))
		}
	}
	return ""
}

func (s *Session) said() (l []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.Items {
		if it.Kind == "user" {
			l = append(l, it.Text)
		}
	}
	return l
}

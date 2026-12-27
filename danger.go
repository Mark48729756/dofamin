package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Уровни доступа: full не спрашивает (кроме стирания диска), auto спрашивает только об опасном, ask обо всём, plan ничего не меняет.
func modeOf(m string) string {
	switch m {
	case "full", "ask", "plan":
		return m
	}
	return "auto" // сюда же попадает прежнее «принимать правки»
}

type risk struct {
	re  *regexp.Regexp
	why string
}

func risky(why, re string) risk { return risk{regexp.MustCompile(`(?i)` + re), why} }

// начало команды: в начале строки или после ; | & ( ` и переноса
const head = "(?:^|[;|&(`{\\n]|\\$\\()\\s*(?:\\S*[/\\\\])?"

var fatal = []risk{
	risky("стирает диск или систему", head+`(?:format(?:\.com)?\s+[a-z]:|diskpart|mkfs|fdisk|parted|wipefs|clear-disk|format-volume|initialize-disk)`),
	risky("стирает диск или систему", `\bdd\b[^\n]*\bof=\s*/dev/`),
	risky("стирает диск или систему", `(?:rm|remove-item|rd|rmdir|del)\b[^\n;|&]*\s["']?(?:/|/\*|~|~/\*?|\$HOME|%userprofile%|\$env:userprofile|[a-z]:\\?\*?|/home|/etc|/usr|c:\\windows|c:\\users)["']?/?\s*(?:$|[;|&\n]|-)`),
}

var danger = []risk{
	risky("выключает или перезагружает компьютер", head+`(?:shutdown|reboot|poweroff|halt|logoff|init\s+[06]|stop-computer|restart-computer|rundll32)|systemctl\s+(?:poweroff|reboot|suspend|hibernate)`),
	risky("удаляет файлы", head+`(?:rm|rmdir|rd|del|erase|unlink|shred|rimraf|remove-item|ri|clear-content|clear-recyclebin|truncate)\b|\s-delete\b|-exec\s+rm|xargs\s+(?:-\S+\s+)*rm|robocopy[^\n]*/mir`),
	risky("удаляет файлы", `shutil\.rmtree|os\.(?:remove|unlink|rmdir|removedirs)|\.unlink\(|fs\.(?:rm|unlink|rmdir)|fs\.promises\.(?:rm|unlink)|rimraf`),
	risky("просит права администратора", head+`(?:sudo|su|doas|pkexec|runas)\b|-verb\s+runas`),
	risky("меняет настройки системы", head+`(?:reg|regedit|schtasks|crontab|sc|sc\.exe|systemctl|service|netsh|ufw|iptables|useradd|userdel|usermod|passwd|chown|icacls|takeown|attrib|bcdedit|vssadmin|setx|set-executionpolicy|new-service|set-service|stop-service|net\s+(?:user|localgroup|stop|start|share))\b|\bhk(?:lm|cu|ey_)|chmod\s+-r|set-mppreference`),
	risky("закрывает другие программы", head+`(?:taskkill|stop-process|kill|pkill|killall)\b`),
	risky("запускает код из интернета", `\|\s*(?:sudo\s+)?(?:ba|z|da)?sh\b|\b(?:iex|invoke-expression)\b|-enc(?:odedcommand)?\b|\bcertutil\b|\bbitsadmin\b|\bmshta\b|<\(\s*curl|downloadstring|frombase64string|base64\s+(?:-d|--decode)`),
	risky("отправляет данные в интернет", `\b(?:curl|wget)(?:\.exe)?\b[^\n]*\s(?:-d|--data\S*|-F|--form\S*|-T|--upload-file|--post-\S+|-X\s*(?:POST|PUT|DELETE))\b|-method\s+(?:post|put|delete)|`+head+`(?:scp|sftp|ftp|ssh|nc|ncat|telnet|rsync)\b|npm\s+publish|twine\s+upload`),
	risky("ставит программы или пакеты", `\b(?:pip3?|pipx|uv|npm|pnpm|yarn|conda|gem|cargo|go|dotnet)\s+(?:-\S+\s+)*(?:install|i|add|uninstall|remove|tool|get)\b|\bnpx\b|\buvx\b|`+head+`(?:apt|apt-get|dnf|yum|pacman|snap|flatpak|brew|winget|choco|scoop|msiexec|install-module|install-package)\b`),
	risky("меняет историю или отправляет код", `\bgit\s+(?:-\S+\s+\S+\s+)*(?:push|reset\s+--hard|clean|filter-branch|rebase|checkout\s+(?:--|\.)|restore|branch\s+-D|stash\s+(?:drop|clear)|remote|config)\b`),
	risky("трогает файлы вне папки проекта", `(?:^|[\s"'=(])(?:~|\$home|\$\{home\}|\$env:\w+|%\w+%)[/\\]`),
	risky("трогает файлы вне папки проекта", `(?:^|[\s"'=(/\\])\.\.(?:[/\\]|\s|$)`),
	risky("читает ключи и пароли", `\.ssh\b|id_rsa|\.aws\b|credentials|\.env\b|login data|wallet\.dat|get-credential|cmdkey|keychain`),
}

var (
	winPath  = regexp.MustCompile(`(?i)(?:^|[\s"'=(])([a-z]:[\\/][^\s"'|;&)]*)`)
	unixPath = regexp.MustCompile(`(?:^|[\s"'=(])(/[\w.*~][^\s"'|;&)]*)`) // одинокая черта это деление, а не путь
	script   = regexp.MustCompile(`(?i)[\w./\\-]+\.(?:py|js|mjs|ts|sh|ps1|bat|cmd|rb|pl)\b`)
)

// why объясняет, чем опасна команда; пусто, если её можно выполнить без вопроса.
func (s *Session) why(cmd string) (reason string, always bool) {
	for _, r := range fatal {
		if r.re.MatchString(cmd) {
			return r.why, true
		}
	}
	for _, r := range danger {
		if r.re.MatchString(cmd) {
			return r.why, false
		}
	}
	paths := winPath
	if runtime.GOOS != "windows" {
		paths = unixPath
	}
	for _, m := range paths.FindAllStringSubmatch(cmd, -1) {
		if p := m[1]; p != "/dev/null" && !s.inside(filepath.Clean(p)) {
			return "трогает файлы вне папки проекта", false
		}
	}
	// заглядываем в скрипт, который запускают: опасное могло уехать туда
	for _, f := range script.FindAllString(cmd, 8) {
		p, err := s.resolve(f)
		if err != nil || !s.inside(p) {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) > 1<<20 {
			continue
		}
		t := s.ownTrash(string(b))
		for _, r := range append(append([]risk{}, fatal...), danger[2], danger[6], risk{shutRe, danger[0].why}) {
			if r.re.MatchString(t) {
				return "внутри " + filepath.Base(p) + ": " + r.why, false
			}
		}
	}
	return "", false
}

var trashRe = regexp.MustCompile(`(?:os\.(?:remove|unlink)\(\s*|(?:pathlib\.)?Path\(\s*)["']([\w.-]+)["']\s*\)(?:\.unlink\([^()]*\))?`)

// ownTrash убирает из текста удаление файла, которого в проекте сейчас нет: скрипт сам создаст его и сам уберёт.
func (s *Session) ownTrash(t string) string {
	return trashRe.ReplaceAllStringFunc(t, func(x string) string {
		if _, err := os.Lstat(filepath.Join(s.Dir, trashRe.FindStringSubmatch(x)[1])); os.IsNotExist(err) {
			return "pass"
		}
		return x
	})
}

var shutRe = regexp.MustCompile(`(?i)(?:system|run|popen|call|exec|spawn|^|\n)\W*\s*(?:shutdown|reboot|poweroff|stop-computer|restart-computer)`)

// allow решает, спрашивать ли человека перед командой.
func (s *Session) needAsk(cmd string) (string, bool) {
	why, always := s.why(cmd)
	switch modeOf(s.mode()) {
	case "full":
		return why, always
	case "ask":
		return why, true
	}
	if why == "" && s.fromWeb() && !calmRe.MatchString(strings.TrimSpace(cmd)) {
		return "перед этим я читал страницы из интернета, проверь команду", true
	}
	return why, why != ""
}

// calmRe: безобидные команды, которым можно верить даже после чтения чужих страниц.
var calmRe = regexp.MustCompile(`(?i)^(?:ls|dir|pwd|cat|type|head|tail|grep|findstr|wc|tree|git\s+(?:status|diff|log)|(?:python3?|py|node|go)\s+(?:--version|-V|version|-m\s+pytest|test)|pytest)\b[^;|&$\x60<>]*$`)

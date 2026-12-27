// Дофамин: приложение с окном в духе настольных ИИ-помощников. Модель работает на этом же ПК или по адресу.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const version = "0.25"

type Config struct {
	URL   string `json:"url"`   // адрес модели, после # ключ
	Local bool   `json:"local"` // пользователь согласился скачать модель на этот ПК
}

var (
	dataDir string
	cfgMu   sync.Mutex
	cfg     Config
)

func loadConfig() {
	if b, err := os.ReadFile(filepath.Join(dataDir, "config.json")); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
}

func setConfig(c Config) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfg = c
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(filepath.Join(dataDir, "config.json"), b, 0o600)
}

func quit(code int) {
	store.stopAll()
	stopModel()
	os.Exit(code)
}

func main() {
	noWindow := flag.Bool("no-window", false, "не открывать окно, только сервер")
	flag.Parse()

	base := dataHome()
	dataDir = filepath.Join(base, "Dofamin")
	if err := os.MkdirAll(filepath.Join(dataDir, "sessions"), 0o700); err != nil {
		alert(fmt.Sprintf("Не могу создать папку %s: %v", dataDir, err))
		os.Exit(1)
	}
	if u, v := runningCopy(); u != "" && v == version && *noWindow { // оболочке достаточно адреса уже запущенного
		fmt.Println(u)
		return
	} else if u != "" && v == version { // уже запущен: просто показываем ещё одно окно
		openWindow(u + "app.html")
		return
	} else if u != "" { // запущена другая версия: иначе открылось бы её старое окно
		replaceOld()
	}
	loadConfig()
	loadPrefs()
	store.load()
	addr, err := startWeb()
	if err != nil {
		alert(fmt.Sprintf("Не смог запуститься: %v", err))
		os.Exit(1)
	}
	resumeModel()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; quit(0) }()

	if *noWindow {
		fmt.Println(addr)
		select {}
	}
	openWindow(addr + "app.html")
	// окно держит соединение; когда закрыли последнее, выходим и выгружаем модель
	for idle, limit := 0, 120; ; time.Sleep(time.Second) {
		if hub.count() > 0 {
			idle, limit = 0, 8
		} else if idle++; idle > limit {
			quit(0)
		}
	}
}

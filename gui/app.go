package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"moor/store"
)

// App Wails bağıntı (binding) katmanı.
type App struct {
	ctx context.Context
	st  *store.Store

	mu     sync.Mutex
	health map[string]healthEntry
}

func NewApp() *App {
	return &App{health: map[string]healthEntry{}}
}

// startup uygulama açıldığında çağrılır.
// jsLogPath arabağlantı (JS↔Go) olaylarını kaydeden hata ayıklama dosyası
// (platformun geçici dizini: Windows %TEMP%, Linux /tmp).
var jsLogPath = filepath.Join(os.TempDir(), "moor_gui_js.log")

func logJS(msg string) {
	line := time.Now().Format("2006-01-02 15:04:05.000") + " " + msg + "\n"
	if f, err := os.OpenFile(jsLogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.WriteString(line)
		f.Close()
	}
}

// Log frontend'den gelen hata ayıklama mesajını dosyaya yazar.
func (a *App) Log(msg string) { logJS("js: " + msg) }

// Env ortam değişkeni değerini döndürür (yalnızca yerel hata ayıklama için).
func (a *App) Env(name string) string { return os.Getenv(name) }

// Platform çalışılan işletim sistemini döndürür (runtime.GOOS);
// frontend, platforma özgü komut/sözdizimi seçiminde kullanır.
func (a *App) Platform() string { return runtime.GOOS }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	logJS("=== uygulama başlatılıyor ===")
	path, err := store.DefaultPath()
	if err != nil {
		path = filepath.Join(os.TempDir(), "moor", "servers.json")
	}
	st, err := store.Load(path)
	if err != nil {
		// Dosya bozuksa boş listeyle başla (kullanıcının verisini ezme).
		fmt.Fprintln(os.Stderr, "sunucu listesi okunamadı:", err)
		st = &store.Store{Path: path}
		logJS("hata: store yüklenemedi: " + err.Error())
	} else {
		logJS("store yüklendi: yol=" + path + " sunucu=" + fmt.Sprint(len(st.List())))
	}
	a.st = st
}

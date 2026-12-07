// Package guiprefs persiste preferências só do processo GUI (sem privilégio).
// Não misturar com config.DeviceState do helper — aquele ficheiro tem a
// chave privada WireGuard e vive em /var/lib (Linux) ou ProgramData (Windows).
package guiprefs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// CloseBehavior controla o botão X da janela (e o lembrete do diálogo).
const (
	CloseAsk            = "ask"
	CloseTray           = "tray"            // esconde; bandeja + túnel ficam
	CloseQuitKeepVPN    = "quit_keep"       // sai da GUI; helper mantém o túnel
	CloseQuitDisconnect = "quit_disconnect" // desliga túnel e sai
)

// Prefs é o JSON em disco no espaço do utilizador.
type Prefs struct {
	CloseBehavior string `json:"close_behavior"`
}

var (
	mu           sync.Mutex
	cached       *Prefs
	pathOverride string
)

// Path devolve o ficheiro de preferências GUI (testável via SetPathForTest).
func Path() string {
	if pathOverride != "" {
		return pathOverride
	}
	return defaultPath()
}

// SetPathForTest só para testes unitários.
func SetPathForTest(p string) {
	mu.Lock()
	defer mu.Unlock()
	pathOverride = p
	cached = nil
}

// Load lê do disco (ou devolve defaults). CloseBehavior vazio → ask.
func Load() Prefs {
	mu.Lock()
	defer mu.Unlock()
	if cached != nil {
		return *cached
	}
	p := Prefs{CloseBehavior: CloseAsk}
	raw, err := os.ReadFile(Path())
	if err == nil {
		_ = json.Unmarshal(raw, &p)
	}
	p.CloseBehavior = normalize(p.CloseBehavior)
	cached = &p
	return p
}

// Save persiste e actualiza a cache em memória (lida no WindowClosing).
func Save(p Prefs) (Prefs, error) {
	p.CloseBehavior = normalize(p.CloseBehavior)
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return Prefs{}, fmt.Errorf("codificando preferências GUI: %w", err)
	}
	path := Path()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Prefs{}, fmt.Errorf("criando pasta de preferências GUI: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return Prefs{}, fmt.Errorf("gravando preferências GUI: %w", err)
	}
	mu.Lock()
	cached = &p
	mu.Unlock()
	return p, nil
}

func normalize(v string) string {
	switch v {
	case CloseTray, CloseQuitKeepVPN, CloseQuitDisconnect, CloseAsk:
		return v
	default:
		return CloseAsk
	}
}

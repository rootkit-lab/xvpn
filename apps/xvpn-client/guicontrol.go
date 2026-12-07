package main

import (
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/rootkit-lab/xvpn/client/internal/guiprefs"
)

const (
	requestCloseChoiceEvent = "xvpn:request-close-choice"
	closeChoiceEvent        = "xvpn:close-choice"
	setClosePrefEvent       = "xvpn:set-close-pref"
)

// guiHost liga o WindowClosing / tray ao diálogo do frontend sem passar
// pelo helper privilegiado.
type guiHost struct {
	mu     sync.Mutex
	app    *application.App
	window application.Window
}

var host guiHost

func (h *guiHost) bind(app *application.App, window application.Window) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.app = app
	h.window = window

	// Frontend → Go sem bindings novos (Call.ByID gerado): Events.
	app.Event.On(closeChoiceEvent, func(e *application.CustomEvent) {
		behavior, remember := parseClosePayload(e.Data)
		applyCloseBehavior(behavior, remember)
	})
	app.Event.On(setClosePrefEvent, func(e *application.CustomEvent) {
		behavior, _ := parseClosePayload(e.Data)
		if _, err := guiprefs.Save(guiprefs.Prefs{CloseBehavior: behavior}); err != nil {
			slog.Warn("set close pref", "err", err)
		}
	})
}

func parseClosePayload(data any) (behavior string, remember bool) {
	behavior = guiprefs.CloseAsk
	switch v := data.(type) {
	case map[string]any:
		if s, ok := v["behavior"].(string); ok {
			behavior = s
		}
		remember = truthy(v["remember"])
	case map[string]string:
		behavior = v["behavior"]
		remember = v["remember"] == "true" || v["remember"] == "1"
	case string:
		behavior = v
	}
	return normalizeClose(behavior), remember
}

func truthy(v any) bool {
	switch r := v.(type) {
	case bool:
		return r
	case string:
		return r == "true" || r == "1"
	case float64:
		return r != 0
	default:
		return false
	}
}

func (h *guiHost) hideToTray() {
	h.mu.Lock()
	w := h.window
	h.mu.Unlock()
	if w != nil {
		w.Hide()
	}
}

func (h *guiHost) showAndFocus() {
	h.mu.Lock()
	w := h.window
	h.mu.Unlock()
	if w == nil {
		return
	}
	w.Show()
	w.Restore()
	w.Focus()
}

func (h *guiHost) quitApp() {
	h.mu.Lock()
	app := h.app
	h.mu.Unlock()
	if app != nil {
		app.Quit()
	}
}

func (h *guiHost) emitCloseChoice() {
	h.mu.Lock()
	app := h.app
	h.mu.Unlock()
	if app == nil {
		return
	}
	h.showAndFocus()
	app.Event.Emit(requestCloseChoiceEvent, nil)
}

// applyCloseBehavior executa a preferência gravada (ou a escolha do diálogo).
func applyCloseBehavior(behavior string, remember bool) {
	behavior = normalizeClose(behavior)
	if remember {
		if _, err := guiprefs.Save(guiprefs.Prefs{CloseBehavior: behavior}); err != nil {
			slog.Warn("save gui close preference", "err", err)
		}
	}
	switch behavior {
	case guiprefs.CloseTray:
		host.hideToTray()
	case guiprefs.CloseQuitKeepVPN:
		host.quitApp()
	case guiprefs.CloseQuitDisconnect:
		go func() {
			svc := &VPNService{}
			if err := svc.Disconnect(); err != nil {
				slog.Warn("disconnect on quit", "err", err)
			}
			host.quitApp()
		}()
	default:
		host.emitCloseChoice()
	}
}

func normalizeClose(v string) string {
	switch v {
	case guiprefs.CloseTray, guiprefs.CloseQuitKeepVPN, guiprefs.CloseQuitDisconnect, guiprefs.CloseAsk:
		return v
	default:
		return guiprefs.CloseAsk
	}
}

// handleWindowClosing: se há preferência memorizada, aplica; senão pergunta.
func handleWindowClosing(e *application.WindowEvent) {
	e.Cancel()
	prefs := guiprefs.Load()
	if prefs.CloseBehavior == guiprefs.CloseAsk || prefs.CloseBehavior == "" {
		host.emitCloseChoice()
		return
	}
	applyCloseBehavior(prefs.CloseBehavior, false)
}

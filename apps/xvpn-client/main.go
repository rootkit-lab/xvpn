package main

import (
	"embed"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/rootkit-lab/xvpn/client/internal/applog"
	"github.com/rootkit-lab/xvpn/client/internal/helper"
	"github.com/rootkit-lab/xvpn/client/internal/ipc"
	"github.com/rootkit-lab/xvpn/client/internal/trayicons"
)

// Evento Wails → frontend: visibilidade real da janela (GTK não dispara
// document.visibilitychange ao esconder na bandeja).
const uiVisibilityEvent = "xvpn:ui-visibility"

// Wails usa o pacote `embed` do Go para embutir os arquivos do frontend
// (server/web/dist depois de `npm run build`) no binário.
//
//go:embed all:frontend/dist
var assets embed.FS

type cliFlags struct {
	helper           bool
	managedByRootsec bool
	disconnect       bool
	quit             bool
}

func parseFlags() cliFlags {
	var f cliFlags
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--helper":
			f.helper = true
		case "--managed-by-rootsec":
			f.managedByRootsec = true
		case "--disconnect":
			f.disconnect = true
		case "--quit":
			f.quit = true
		}
	}
	if os.Getenv("ROOTSEC_SESSION") == "1" {
		f.managedByRootsec = true
	}
	return f
}

func main() {
	// Um único binário serve dois papéis (ver PLAN.md §7.3 e
	// .cursor/rules/go-client.mdc): rodando com --helper, é o processo
	// privilegiado que fala com TUN/rotas (instalado como serviço de
	// sistema — ver deploy/systemd/xvpn-client-helper.service); sem essa
	// flag, é a GUI Wails sem privilégio, que só conversa com o helper via
	// IPC.
	// Subcomandos headless (sem GUI), falando com o helper por IPC: a golden
	// image do XVDI faz o enrollment no primeiro boot, onde não há sessão
	// gráfica para a tela de enrollment da GUI (issue #174).
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "enroll":
			runEnrollCLI(os.Args[2:])
			return
		case "connect":
			runConnectCLI()
			return
		}
	}

	flags := parseFlags()
	if flags.helper {
		runHelper()
		return
	}
	if flags.disconnect && flags.quit {
		runDisconnectQuit()
		return
	}
	runGUI(flags.managedByRootsec)
}

func runDisconnectQuit() {
	applog.Setup("xvpn-client-gui")
	svc := &VPNService{}
	if err := svc.Disconnect(); err != nil {
		slog.Warn("disconnect on quit", "err", err)
	}
	os.Exit(0)
}

// runEnrollCLI faz o enrollment headless pelo helper privilegiado. O par de
// chaves WireGuard é gerado dentro deste dispositivo (helper → apiclient) e só
// a chave pública vai para o servidor — o servidor nunca emite a privada.
func runEnrollCLI(args []string) {
	applog.Setup("xvpn-client-enroll")
	if len(args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: xvpn-client enroll <url-do-servidor> <convite> <nome-do-dispositivo> [mtu]")
		os.Exit(2)
	}
	req := helper.EnrollRequest{ServerBaseURL: args[0], InviteToken: args[1], DeviceName: args[2]}
	if len(args) > 3 {
		mtu, err := strconv.Atoi(args[3])
		if err != nil {
			fmt.Fprintln(os.Stderr, "mtu inválido:", args[3])
			os.Exit(2)
		}
		req.MTU = mtu
	}

	client, err := ipc.Dial()
	if err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível falar com o helper (xvpn-client-helper.service ativo?):", err)
		os.Exit(1)
	}
	defer client.Close()

	var resp helper.EnrollResponse
	if err := client.Call(ipc.MethodEnroll, req, &resp); err != nil {
		fmt.Fprintln(os.Stderr, "enrollment falhou:", err)
		os.Exit(1)
	}
	fmt.Println("dispositivo enrolado, IP atribuído:", resp.AssignedIP)
}

// runConnectCLI sobe o túnel de um dispositivo já enrolado (headless).
func runConnectCLI() {
	applog.Setup("xvpn-client-connect")
	client, err := ipc.Dial()
	if err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível falar com o helper (xvpn-client-helper.service ativo?):", err)
		os.Exit(1)
	}
	defer client.Close()

	if err := client.Call(ipc.MethodConnect, nil, nil); err != nil {
		fmt.Fprintln(os.Stderr, "conexão falhou:", err)
		os.Exit(1)
	}
	fmt.Println("conectado")
}

func runHelper() {
	applog.Setup("xvpn-client-helper")
	// RunPrivileged: no Windows detecta SCM e corre como Service; no
	// Linux (e consola Windows) fica em foreground — ver
	// internal/helper/run_windows.go e deploy/systemd/.
	if err := helper.RunPrivileged(); err != nil {
		slog.Error("helper exited", "err", err)
		os.Exit(1)
	}
}

// watchUIVisibility emite xvpn:ui-visibility quando a janela GTK muda de
// visível/oculta — cobre bandeja, botão fechar e clique no ícone da tray.
func watchUIVisibility(app *application.App, window application.Window) {
	const interval = 500 * time.Millisecond
	var lastVisible bool
	var hasLast bool
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	emit := func(visible bool) {
		app.Event.Emit(uiVisibilityEvent, map[string]bool{"visible": visible})
	}
	for range ticker.C {
		visible := window.IsVisible()
		if hasLast && visible == lastVisible {
			continue
		}
		hasLast = true
		lastVisible = visible
		emit(visible)
	}
}

func runGUI(managedByRootsec bool) {
	// Ubuntu 24.04 AppArmor blocks bwrap userns; WebKitGTK then dies with
	// "Failed to fully launch dbus-proxy" / SIGTRAP (common on XVDI/VMs).
	if os.Getenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS") == "" {
		_ = os.Setenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS", "1")
	}
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	applog.Setup("xvpn-client-gui")
	var mainWindow application.Window

	app := application.New(application.Options{
		Name:        "XVPN",
		Description: "Cliente desktop da VPN privada XVPN",
		Services: []application.Service{
			application.NewService(&VPNService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		// Sem isto, cada clique no ícone do menu/.desktop ou o
		// autostart duplicado abria outro processo (várias janelas/
		// bandejas). Com UniqueID, a segunda invocação só sinaliza a
		// primeira — ver https://v3.wails.io/guides/single-instance
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.ihuull.xvpn",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				if mainWindow == nil || managedByRootsec {
					return
				}
				mainWindow.Show()
				mainWindow.Restore()
				mainWindow.Focus()
			},
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "XVPN",
		Width:            420,
		Height:           620,
		BackgroundColour: application.NewRGB(15, 17, 21),
		URL:              "/",
	})
	mainWindow = window

	// Sem isto, o botão "x" da janela dispara o handler padrão do Wails
	// (WindowClosing → destrói a janela de fato, ver
	// pkg/application/webview_window.go). Nesse ponto "Mostrar XVPN" na
	// bandeja não tem mais nada pra mostrar — o app parece ter travado.
	// RegisterHook roda ANTES desse handler padrão (que é um listener via
	// OnWindowEvent, não um hook — hooks sempre são processados primeiro
	// e um Cancel() aqui impede o listener padrão de rodar), então
	// cancelamos o fechamento e só escondemos a janela: fica minimizada
	// na bandeja, pronta para "Mostrar XVPN" trazer de volta.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		window.Hide()
	})

	go watchUIVisibility(app, window)

	tray := setupTray(app, window)
	go monitorTray(tray)

	if managedByRootsec {
		window.Hide()
		go managedAutoConnect()
	}

	if err := app.Run(); err != nil {
		slog.Error("gui exited", "err", err)
		os.Exit(1)
	}
}

// trayHandles guarda as referências que monitorTray precisa atualizar
// periodicamente (ícone/tooltip conforme o status, itens habilitados só
// quando fazem sentido) — ver ROADMAP.md Fase 6 ("ícone de bandeja
// completo").
type trayHandles struct {
	tray            *application.SystemTray
	menu            *application.Menu
	connectItem     *application.MenuItem
	disconnectItem  *application.MenuItem
	homeFilesItem   *application.MenuItem
	sharedFilesItem *application.MenuItem
	filebrowserItem *application.MenuItem
}

// setupTray registra o ícone de bandeja: clique curto mostra/esconde a
// janela principal; o menu tem atalhos de conectar/desconectar e de
// arquivos do servidor (Fase 5) sem precisar abrir a janela. O estado
// visual (ícone, tooltip, itens habilitados) é atualizado por
// monitorTray, não aqui.
func setupTray(app *application.App, window application.Window) *trayHandles {
	tray := app.SystemTray.New()
	tray.SetIcon(trayicons.Disconnected)
	tray.SetTooltip("XVPN — desconectado")
	tray.AttachWindow(window).WindowOffset(4)

	menu := application.NewMenu()
	menu.Add("Mostrar XVPN").OnClick(func(_ *application.Context) {
		window.Show()
		window.Focus()
	})
	menu.AddSeparator()
	connectItem := menu.Add("Conectar").OnClick(func(_ *application.Context) {
		go func() {
			svc := &VPNService{}
			// Sem sessão do painel (mesmo JWT do marketplace), abre a janela
			// para o fluxo AnyConnect — usuário/senha antes do túnel. Com
			// sessão válida nesta execução, sobe o túnel direto.
			if !svc.MarketplaceSessionStatus().LoggedIn {
				window.Show()
				window.Focus()
				app.Event.Emit("xvpn:request-connect-auth")
				return
			}
			if err := svc.Connect(); err != nil {
				slog.Warn("tray connect failed", "err", err)
			}
		}()
	})
	disconnectItem := menu.Add("Desconectar").OnClick(func(_ *application.Context) {
		go func() {
			svc := &VPNService{}
			if err := svc.Disconnect(); err != nil {
				slog.Warn("tray disconnect failed", "err", err)
			}
		}()
	})
	menu.AddSeparator()
	homeFilesItem := menu.Add("Meus arquivos").OnClick(func(_ *application.Context) {
		go func() {
			svc := &VPNService{}
			if err := svc.OpenServerFiles("smb-home"); err != nil {
				slog.Warn("tray open smb home failed", "err", err)
			}
		}()
	})
	sharedFilesItem := menu.Add("Compartilhado").OnClick(func(_ *application.Context) {
		go func() {
			svc := &VPNService{}
			if err := svc.OpenServerFiles("smb-shared"); err != nil {
				slog.Warn("tray open smb shared failed", "err", err)
			}
		}()
	})
	filebrowserItem := menu.Add("Arquivos (navegador)").OnClick(func(_ *application.Context) {
		go func() {
			svc := &VPNService{}
			if err := svc.OpenServerFiles("filebrowser"); err != nil {
				slog.Warn("tray open filebrowser failed", "err", err)
			}
		}()
	})
	menu.AddSeparator()
	menu.Add("Sair").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)

	// Estado inicial: sem status ainda consultado, trata como
	// desconectado/desabilitado até a primeira rodada de monitorTray.
	connectItem.SetEnabled(true)
	disconnectItem.SetEnabled(false)
	homeFilesItem.SetEnabled(false)
	sharedFilesItem.SetEnabled(false)
	filebrowserItem.SetEnabled(false)
	menu.Update()

	return &trayHandles{
		tray:            tray,
		menu:            menu,
		connectItem:     connectItem,
		disconnectItem:  disconnectItem,
		homeFilesItem:   homeFilesItem,
		sharedFilesItem: sharedFilesItem,
		filebrowserItem: filebrowserItem,
	}
}

// trayMonitorInterval balanceia responsividade visual (o usuário vê o
// ícone mudar rápido depois de clicar Conectar) contra custo de ficar
// batendo no socket IPC o tempo todo — mesma ordem de grandeza do
// polling que a janela principal já faz (ver frontend/src/App.tsx).
const trayMonitorInterval = 3 * time.Second

// monitorTray roda pelo resto da vida do processo GUI, mantendo o ícone
// da bandeja, o tooltip e quais itens do menu estão habilitados
// sincronizados com o status real do túnel — inclusive durante uma
// reconexão automática (ver internal/helper/reconnect.go), que fica
// visualmente diferente de "conectado" e de "desconectado".
func monitorTray(h *trayHandles) {
	svc := &VPNService{}
	ticker := time.NewTicker(trayMonitorInterval)
	defer ticker.Stop()
	wasConnected := false
	for {
		status, err := svc.Status()
		if err != nil {
			status = StatusView{}
		}
		applyTrayStatus(h, status)
		if status.Connected && !wasConnected {
			go registerSSHKeyInBackground()
			// Monta shares Samba (guest/GVFS) assim que o túnel sobe —
			// inclusive se o app abriu já conectado. Cosmic Files só
			// abre pasta local; o mount precisa existir antes do clique.
			go svc.mountFileSharesBestEffort()
		}
		if wasConnected && !status.Connected {
			// Queda do túnel (Disconnect, kill switch, perda de rede):
			// some com mounts/ícones SMB — não deixar "shared on …" no
			// gerenciador com a VPN desligada.
			go svc.unmountFileSharesBestEffort()
		}
		wasConnected = status.Connected
		<-ticker.C
	}
}

// sshKeyRegistered marca que a chave deste dispositivo já chegou ao
// servidor nesta sessão — só em caso de sucesso, para uma falha
// passageira (servidor reiniciando, túnel recém-subido) ser retentada na
// próxima vez que o túnel subir, em vez de a cada poll.
var sshKeyRegistered atomic.Bool

// registerSSHKeyInBackground é o que faz o critério de saída da Fase 14.2
// valer: quando o admin liga o SFTP de alguém, a chave daquela pessoa já
// está no servidor desde a primeira vez que ela abriu o XVPN, sem ninguém
// ter pedido nada a ela. Por isso é silencioso — é conveniência de fundo,
// não uma ação que o usuário disparou, e um popup aqui seria ruído sobre
// algo que ele não sabe o que é.
func registerSSHKeyInBackground() {
	if sshKeyRegistered.Load() {
		return
	}
	svc := &VPNService{}
	result, err := svc.RegisterSSHKey()
	if err != nil {
		slog.Warn("ssh key auto-register failed", "err", err)
		return
	}
	sshKeyRegistered.Store(true)
	slog.Info("ssh key registered",
		"fingerprint", result.Fingerprint,
		"changed", result.Changed,
		"sftp_enabled", result.SFTPEnabled,
		"forge_registered", result.ForgeRegistered,
	)
}

func applyTrayStatus(h *trayHandles, status StatusView) {
	var icon []byte
	tooltip := "XVPN"

	switch {
	case !status.HelperReachable:
		icon = trayicons.Error
		tooltip = "XVPN — serviço indisponível"
	case status.Reconnecting:
		icon = trayicons.Reconnecting
		tooltip = "XVPN — reconectando (tentativa " + strconv.Itoa(status.ReconnectAttempt+1) + ")"
	case status.Connected:
		icon = trayicons.Connected
		tooltip = "XVPN — conectado"
		if status.AssignedIP != "" {
			tooltip += " (" + status.AssignedIP + ")"
		}
		if status.KillSwitchActive {
			tooltip += " · kill switch ativo"
		}
	default:
		icon = trayicons.Disconnected
		tooltip = "XVPN — desconectado"
	}

	h.tray.SetIcon(icon)
	h.tray.SetTooltip(tooltip)
	h.connectItem.SetEnabled(!status.Connected)
	h.disconnectItem.SetEnabled(status.Connected)
	// Os dois itens de Samba dependem também do toggle do painel: sem ele
	// o compartilhamento nem existe do outro lado (ver ROADMAP.md Fase
	// 14). O FileBrowser não depende disso — é acesso web pelo túnel.
	h.homeFilesItem.SetEnabled(status.Connected && status.SambaEnabled)
	h.sharedFilesItem.SetEnabled(status.Connected && status.SambaEnabled)
	h.filebrowserItem.SetEnabled(status.Connected)
	h.menu.Update()
}

// managedAutoConnect sobe o túnel quando RootSec passou credenciais via env.
// Credenciais ficam só em memória do processo — nunca logadas.
func managedAutoConnect() {
	user := os.Getenv("ROOTSEC_XVPN_USER")
	pass := os.Getenv("ROOTSEC_XVPN_PASS")
	if user == "" || pass == "" {
		return
	}
	// Helper pode demorar um pouco após o spawn do GUI.
	for attempt := 0; attempt < 10; attempt++ {
		time.Sleep(2 * time.Second)
		svc := &VPNService{}
		status, err := svc.Status()
		if err != nil || !status.HelperReachable {
			continue
		}
		if err := svc.ConnectWithPanelAuth(user, pass); err != nil {
			slog.Warn("managed auto-connect failed", "err", err)
		} else {
			slog.Info("managed auto-connect ok")
		}
		return
	}
	slog.Warn("managed auto-connect: helper indisponível após espera")
}

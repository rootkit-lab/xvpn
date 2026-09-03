# Windows E2E (Fase 70.2)

Validação manual do `xvpn-client` numa VM/hardware Windows real: enrollment, túnel, kill switch, reconexão, split-tunnel e instalador NSIS com **Windows Service** do helper.

Hub de produção: `66.29.147.100` · painel: `https://xvpn.ihuull.com` · console: `https://xadmin.corp.ihuull.com` (só via VPN).

## Pré-requisitos

1. VM Windows 10/11 limpa (ou host dedicado) com acesso à internet.
2. Instalador NSIS da release/`main` (ou da branch sob teste): `xvpn-client-*-installer.exe`.
3. Convite de enrollment gerado no painel (utilizador de teste; apagar o peer no fim).
4. Conta admin na VM (UAC — o instalador pede elevação).

## Instalação limpa

1. Copiar o `.exe` do instalador para a VM; executar como admin.
2. Aceitar o caminho por defeito (`Program Files\rootkit-lab\XVPN` ou similar).
3. Verificar o Service:

```powershell
sc.exe query xvpn-client-helper
# STATE deve ser RUNNING

Get-Service xvpn-client-helper | Format-List *
```

4. Abrir a GUI pelo atalho **XVPN**. Se a UI disser helper indisponível:

```powershell
sc.exe qc xvpn-client-helper
Get-WinEvent -LogName Application -MaxEvents 30 | Where-Object { $_.ProviderName -match 'xvpn|XVPN' }
# Event Viewer → Windows Logs → Application / System
```

## Enrollment + conexão

1. Na GUI: URL do servidor `https://xvpn.ihuull.com`, código de convite, nome do dispositivo.
2. **Conectar** — status deve mostrar IP em `10.66.80.0/24` (pool users).
3. Confirmar Samba/SFTP: se o painel tem SMB on para o user, a UI **não** deve mostrar «Samba desabilitado» após alguns segundos (refresh `/api/me` com retry + poll ~45s — issue #14). Workaround: Disconnect → Connect.
4. Smoke de conectividade:

```powershell
# Hub infra (só com túnel)
ping 10.66.66.1

# DNS intranet (após hosts/resolução do helper)
Resolve-DnsName xadmin.corp.ihuull.com
```

5. **Desconectar** — `ping 10.66.66.1` falha; internet normal continua.

## Arquivos / Samba no Windows

Shares são **guest** no Samba (auth = VPN, `PLAN.md` §6.9). Dois pré-requisitos no hub/cliente:

1. **UFW no hub:** `445/tcp` permitido **só** em `wg0` (`ufw allow in on wg0 proto tcp to any port 445`) — sem isto o peer faz ping mas SMB falha (issue #15).
2. **Windows:** `AllowInsecureGuestAuth=1` (NSIS + helper LocalSystem). Sem isto Explorer recusa guest SMB.

```powershell
Get-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters AllowInsecureGuestAuth
# deve ser 1 — o instalador NSIS e o helper (LocalSystem) gravam isto
Test-NetConnection 10.66.66.1 -Port 445   # TcpTestSucceeded = True
```

Se Explorer mostrar «dispositivo não está funcionando» / erro 53: confirmar UFW 445/wg0 + DWORD acima, depois **Disconnect → Connect**.  
«Não foi possível localizar o nome de usuário»: não usar conta Guest local — o cliente mapeia sessão anónima.

Botões Arquivos/Shared/XDriver usam `ShellExecute` (sem `cmd.exe` — issue #13).


## Kill switch

1. Preferências → ligar **Kill switch** → Conectar.
2. Com túnel ativo, tentar tráfego fora do túnel (ex.: forçar interface física) — deve falhar / timeout.
3. Simular queda: desativar o adaptador Wintun/`xvpn` no Device Manager **sem** Disconnect na GUI — kill switch deve permanecer a bloquear até reconectar ou Disconnect explícito.
4. Disconnect na GUI → internet normal volta.

A sessão WFP é **dinâmica**: se o processo do Service morrer, o kernel remove os filtros (máquina não fica sem net permanente).

## Reconexão automática

1. Preferências → **Auto reconnect** ligado (default em devices novos).
2. Com túnel conectado, derrubar a interface do túnel (ou `sc stop` **não** — isso mata o helper).
3. Em ~1–10 s a GUI deve mostrar reconectando → conectado de novo; handshake novo no status.

## Split-tunnel

1. Preferências → **Split tunnel** → (re)Conectar.
2. Só `10.66.66.0/24` (infra) e `10.66.96.0/24` (XEC2) devem ir pelo túnel; tráfego geral sai pela rota default da LAN.
3. Desligar split-tunnel e reconectar → full-tunnel (`0.0.0.0/0` ou o que o servidor concedeu).

## Uninstall

1. Apps e recursos → desinstalar XVPN (ou o uninstaller em `$INSTDIR`).
2. Confirmar:

```powershell
sc.exe query xvpn-client-helper
# deve falhar: serviço inexistente
```

3. `%ProgramData%\XVPN` pode permanecer (reinstall reutiliza enrollment). Apagar manualmente se for teste descartável:

```powershell
Remove-Item -Recurse -Force "$env:ProgramData\XVPN"
```

## Critério de aceite (issue #1 / ROADMAP 70.2)

| Check | OK? |
|-------|-----|
| NSIS instala e Service `RUNNING` | |
| Enroll + connect ao hub de produção | |
| Disconnect limpa rotas / kill switch | |
| Kill switch bloqueia bypass durante queda | |
| Auto-reconnect restabelece túnel | |
| Split-tunnel limita rotas a infra+XEC2 (`10.66.66.0/24`, `10.66.96.0/24`) | |
| Uninstall remove o Service | |

Anexar resultados (screenshot ou output `sc query` / ping) num comment da issue XGIT `#1`.

## Desenvolvimento (sem instalador)

```powershell
# Admin — consola (não Service)
.\xvpn-client.exe --helper

# Outro terminal — GUI
.\xvpn-client.exe
```

Para registar o Service à mão (mesmo que o NSIS):

```powershell
sc.exe create xvpn-client-helper binPath= "`"C:\Path\To\xvpn-client.exe`" --helper" start= auto DisplayName= "XVPN Client Helper"
sc.exe description xvpn-client-helper "Manages the WireGuard tunnel for XVPN (privileged helper)"
sc.exe start xvpn-client-helper
```

## Referências

- Código Service: `apps/xvpn-client/internal/helper/run_windows.go`
- NSIS: `apps/xvpn-client/build/windows/nsis/project.nsi`
- Kill switch WFP: `apps/xvpn-client/internal/platform/windows/killswitch_windows.go`
- `ROADMAP.md` Fase 70.2 · `PLAN.md` §7.3

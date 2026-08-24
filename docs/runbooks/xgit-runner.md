# XGIT runner

O control-plane enfileira `CiJob`; ele nao executa Actions. Para consumir jobs, um peer precisa estar registrado no XGIT com `role=runner` e rodar `xvpn-runner` dentro da VPN.

## Provisionamento

1. Em `xadmin.corp.ihuull.com` → Compute, cadastre o host com `role=runner`, um hostname unico e IP WireGuard na sub-rede `10.66.66.0/24`.
2. Gere o runner token em `POST /api/servers/:id/runner-token`. O token aparece uma vez; guarde-o no arquivo de ambiente do peer, fora do Git.
3. No peer, instale Docker e `nektos/act` (`act` no `PATH`).
4. Compile/instale o binario separado `xvpn-runner` e a unidade `server/deploy/xvpn-runner.service`.
5. Crie `/etc/xvpn/xvpn-runner.env` com:

```text
XVPN_CI_URL=http://10.66.66.1:8080
XVPN_RUNNER_TOKEN=<token emitido no Compute>
XVPN_GIT_HOST=https://xgit.corp.ihuull.com
```

6. Habilite o servico:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now xvpn-runner.service
sudo journalctl -u xvpn-runner.service -f
```

## Diagnostico

```bash
systemctl status xvpn-runner.service
command -v act
docker info
```

Na API do projeto, `GET /api/projects/<org>/<slug>/runners` deve retornar o peer. Na aba Actions, jobs `pending` passam para `running` depois do claim.

O computador de desenvolvimento nao e runner automaticamente. Ele so pode ser usado se estiver registrado como peer, tiver IP WireGuard aceito e possuir Docker/act.

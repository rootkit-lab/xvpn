# server/cmd/xg — ESPELHO (não editar aqui)

A origem canônica do `xg` é **`rootkit-lab/x-cli`** (`cmd/xg`), consolidada no épico
[xcorp/xvpn#183](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/183): um repo único de
tooling com `cmd/xc` + `cmd/xg` + `xc_mcp`.

Esta cópia existe **apenas** porque a CI do xvpn compila o `xg` no próprio checkout:

- `.github/workflows/release-client.yml` (`cd server && go install ./cmd/xg`)
- `.github/scripts/cursor-pr-review.py` (`go build -o … ./cmd/xg`)

Enquanto essa migração da CI (clonar o `x-cli` no runner) não for feita, **não** adicione
features novas aqui — o porcelain (`xg entregar`, `xg tarefa`) e correções vão para o
`x-cli`. Ao sincronizar, copie de `labs/x-cli/cmd/xg/`.

Follow-up (risco de produção, PR próprio): migrar `release-client.yml` e
`cursor-pr-review.py` para compilar o `xg` a partir do clone `rootkit-lab/x-cli`,
e então remover este espelho.

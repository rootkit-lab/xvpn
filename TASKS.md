# TASKS — Runner fetch tag before act

> Branch: `fix/runner-fetch-release-tag`
> PR: _(ship-pr)_

## Objetivo

`git fetch` da tag **dentro** do act (HTTPS) retorna 502. O runner deve buscar `inputs.tag` no origin autenticado **antes** de chamar o act.

## Checklist

- [x] `xvpn-runner` checkout `inputs.tag` pré-act
- [x] Remover step frágil nos workflows release-*
- [ ] Land + deploy `--only runner` + redispatch release-client

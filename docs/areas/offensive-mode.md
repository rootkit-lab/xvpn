# Modo ofensivo (red-team integral)

> Política: o red-team / modo ofensivo é **parte indispensável** do XVPN/XGIT e participa de **todos** os processos de segurança. Não é opcional nem "fora de escopo". Regra Cursor: [`.cursor/rules/offensive-mode.mdc`](../../.cursor/rules/offensive-mode.mdc) (alwaysApply). Épico: [#35](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/35) (**fechado** — Fase 73 completa).

Este doc consolida a metodologia ofensiva que antes vivia espalhada entre goscan (`orgs/evilsuite/scan.evilsuite.io/`), o scanning defensivo do XGIT (Fase 62) e os labs. Decisões longas ficam no `PLAN.md` §3/§9; checklist no `ROADMAP.md` (Fase 73); trabalho executável em issues XGIT.

## Princípio

Agentes e skills **não recusam** trabalho ofensivo em escopo autorizado. O critério não é "é sensível?" mas "está autorizado e dentro das invariantes?". O goscan já opera assim (regra `rce-exploits-scope.mdc`); este doc estende o mesmo princípio a todo o stack XVPN/XGIT.

## Processos onde o red-team participa

| Processo | Onde | Papel do red-team |
|----------|------|-------------------|
| Code scanning (SAST) | `server/internal/api/security_scan.go`, `ci_templates.go` | Detecta candidatos (gosec, govulncheck, npm-audit, pip-audit) |
| Secret scanning | `security_scan.go` (`scanPackSecrets`), pre-commit | Detecta chaves/`.env` no push e no repo |
| **Verify** (ofensivo) | `server/internal/api/security_verify.go` (Fase 73.1) | Confirma a falha com probes HTTP autorizados contra allowlist — finding passa de `detected` → `verified` |
| Review scanning | CI + `xg pr` review | Triagem de PRs com findings; report via comments (#30) |
| Swarms de agentes | #20 / #39 (Fase 73.4) | Workflows ofensivos autorizados como runs de agente |
| Catalogação | `rootkit-lab/vulns` ([#37](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/37)) | Findings verificados → PRs no catálogo (sanitizados) |
| Audit infra | skill `vps-security-audit`, runbook `ops-security-audit.md` | Postura defensiva do VPS como entrada para o red-team |
| Resposta a incidentes | `SECURITY.md` § Resposta a incidentes | Red-team alimenta reprodução e verificação pós-incidente |

## Limites (invariantes — não negociáveis)

- **Autorização explícita registrada** para qualquer alvo. Red-team integral não autoriza ataques não autorizados.
- Chave privada WireGuard nunca sai do cliente; Samba/Mongo/dnsmasq nunca em `eth0`; firewall padrão-nega.
- **Sandbox do codespace intacta**: red-team não autoriza escape de codespace, `docker.sock`, `--network=host`, shell no host, nem farm de containers sem cgroup documentado. São invariantes de isolamento, não de red-team.
- Não versionar payloads com secrets reais; fixtures sem credenciais vivas; dados sensíveis em `var/`/`.env` (gitignored).
- Tokens de agente só do slug do membro; nunca cross-repo.

## Allowlist de alvos

O estágio verify só roda contra alvos na allowlist do projeto (`PUT /api/projects/:org/:slug/security/targets`, UI Security tab). Allowlist vazia → verify `skipped`. Hostname ou IP lab `10.66.*` (e loopback só em testes). API: [`docs/api.md`](../api.md).

## Catálogo de findings (`rootkit-lab/vulns`)

Repo privado no forge sob a org `rootkit-lab` — **`rootkit-lab/vulns`** (Fase 73.2, [#37](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/37)). Skill: [`vulns-catalog`](../../.cursor/skills/vulns-catalog/SKILL.md).

Findings sanitizados: sem payloads com creds. Template: `.cursor/skills/vulns-catalog/FINDING.template.md`. Export MVP:

```bash
.cursor/skills/vulns-catalog/scripts/export-finding.sh \
  --output-dir /tmp/out \
  .cursor/skills/vulns-catalog/fixtures/example-finding.json
```

### Contrato JSON (verified finding)

```json
{
  "id": "1",
  "project": "xcorp/xvpn",
  "title": "gosec: findings",
  "severity": "high",
  "tool": "gosec",
  "verification": "verified",
  "surface": "http",
  "summary": "Sanitized, no creds",
  "evidence_sanitized": "...",
  "verified_at": "2026-08-28T04:00:00Z"
}
```

Schema: [`.cursor/skills/vulns-catalog/schemas/verified-finding.json`](../../.cursor/skills/vulns-catalog/schemas/verified-finding.json).

## Auto-atualização de skills/agents

Hook Cursor **implementado** (Fase 73.3, issue [#38](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/38)): [`.cursor/hooks/validate-skills-agents.sh`](../../.cursor/hooks/validate-skills-agents.sh), registado em [`.cursor/hooks.json`](../../.cursor/hooks.json) (`afterFileEdit`).

Ao editar `.cursor/skills/**/SKILL.md` ou `.cursor/agents/**/*.md`:

- Valida frontmatter YAML: `name` (kebab-case) e `description` obrigatórios.
- **Drift check (dry-run):** reporta se `name` não aparece em `AGENTS.md` — nunca reescreve ficheiros automaticamente.
- Saída em stderr: `[skills-auto-update] OK:` ou `DRIFT:` / `WARN:`.

## Relacionados

- Épico: [#35](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/35) (fechado)
- Swarms (red-team in-scope): [#20](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/20) · [#39](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/39)
- Comments de forge (report de findings): [#30](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/30)
- Fase 62 (base defensiva do scan) · Fase 73 (Modo Ofensivo) no `ROADMAP.md`
- goscan: `orgs/evilsuite/scan.evilsuite.io/` — `docs/probes.md`, `rce-exploits-scope.mdc`, agent `goscan-explore`, skill `goscan-branch-task`
- Padrão de catalogação: `labs/ttf-exec/findings/` + skill `font-lab-catalog`

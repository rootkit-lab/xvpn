# TASKS — melhorar markdown XGIT

> Branch: `feat/xgit-markdown-improve`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/38
> Fase: XGIT UX

## Objetivo

Markdown no forge próximo do GitHub: imagens do repo, tipografia/tabelas, TOC, bodies de issue/PR.

## Checklist

- [x] GET `/raw` para bytes + Content-Type
- [x] `resolveUrl` + AuthImage no MarkdownPreview
- [x] TOC / rehype-slug
- [x] Issues, MR, wiki, README, Play Store changelog
- [x] Testes
- [x] Conflito com main (#37) resolvido

## Critério de saída

README com logo relativo renderiza; issues mostram MD.

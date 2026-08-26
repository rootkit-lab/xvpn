# Changelog

## [0.1.3](https://github.com/xcorp/xvpn/compare/xvpn-server-v0.1.2...xvpn-server-v0.1.3) (2026-08-26)


### Bug Fixes

* **xgit:** expose merged state on GraphQL pull request nodes ([8511047](https://github.com/xcorp/xvpn/commit/8511047c0edd3d6edc84372d827bcebb47028091))

## [0.1.2](https://github.com/xcorp/xvpn/compare/xvpn-server-0.1.1...xvpn-server-v0.1.2) (2026-08-26)


### Features

* **xgit:** paginação da lista Actions (69.7) ([ca1c1af](https://github.com/xcorp/xvpn/commit/ca1c1af6ac24c08870911811b19cf494e3c88901))

## [0.1.1](https://github.com/xcorp/xvpn/compare/xvpn-server-v0.1.0...xvpn-server-v0.1.1) (2026-08-25)


### Features

* **xgit:** Actions job viewer, live logs e fail-fast ([754b003](https://github.com/xcorp/xvpn/commit/754b003a39e7f731f5a07cc05640276268518b78))
* **xgit:** actions_fork_prs e docs de Codespaces fixos ([e51d92e](https://github.com/xcorp/xvpn/commit/e51d92e2df49d49fcab20ed64e927bd80ded692f))
* **xgit:** Danger zone — archive, transfer e delete de repos ([56245e9](https://github.com/xcorp/xvpn/commit/56245e93e72eccfdfd628958d4bf88e9d845b9a1))
* **xgit:** deploy keys por repositório com ACL no git-shell ([dcfcf3d](https://github.com/xcorp/xvpn/commit/dcfcf3d2bb4025651df339371e2ac567fdd7e39b))
* **xgit:** environments e secrets por ambiente ([c19a53c](https://github.com/xcorp/xvpn/commit/c19a53cc91089a6279b00cd83d7c5da9a6c1a74f))
* **xgit:** Rulesets MVP — approvals e status checks na proteção ([4f148e0](https://github.com/xcorp/xvpn/commit/4f148e05e36e45a66d56c413de485d10cf411855))
* **xgit:** webhooks do repo (API, entrega HMAC e Settings UI) ([39f5b1d](https://github.com/xcorp/xvpn/commit/39f5b1dce0e67282bb1fd5ab6b3d6080bdf5f541))


### Bug Fixes

* **ci:** desbloqueia pipeline no runner act ([9012115](https://github.com/xcorp/xvpn/commit/90121154d947a8ba63ab22d0cbd06851ae621286))
* **runner:** GITHUB_REPOSITORY explícito para act no forge ([e30c777](https://github.com/xcorp/xvpn/commit/e30c777ffe06b9b21105adaba25b89ecc67999a3))

## 0.1.0 (2026-08-19)


### Features

* adiciona chrome Workspace, social e xvpn-chat ([#57](https://github.com/rootkit-lab/xvpn/issues/57)) ([00d20b7](https://github.com/rootkit-lab/xvpn/commit/00d20b71f7bbbb1f3e6281644de64f7d2af0856b))
* adiciona landing pública com lista de espera e identidade visual (logo) ([#10](https://github.com/rootkit-lab/xvpn/issues/10)) ([2c1eb73](https://github.com/rootkit-lab/xvpn/commit/2c1eb7326a730713f612ba773136a105190f5a62))
* adiciona messenger ICQ com dock global ([#60](https://github.com/rootkit-lab/xvpn/issues/60)) ([27ab83b](https://github.com/rootkit-lab/xvpn/commit/27ab83b354d09f682a0b776b1778a38c995ff5a6))
* adiciona observabilidade da Fase 8 (logs estruturados e métricas) ([#13](https://github.com/rootkit-lab/xvpn/issues/13)) ([1b5b028](https://github.com/rootkit-lab/xvpn/commit/1b5b028f90817f30033ab16831a7b0035fb6a4fe))
* **chat:** abre conversas em janelas no rodapé como o Facebook ([#65](https://github.com/rootkit-lab/xvpn/issues/65)) ([8b4b5b0](https://github.com/rootkit-lab/xvpn/commit/8b4b5b0ab375e4f7a7ed9b3794c6cdb6972fed11))
* **chat:** alinha o messenger ao client e adiciona mídia, recibos e settings ([#67](https://github.com/rootkit-lab/xvpn/issues/67)) ([c89025b](https://github.com/rootkit-lab/xvpn/commit/c89025bd6f2dd374a9f60be99ef69323906f6221))
* **client:** abre xchat/xgroup e resolve *.corp com a VPN ([#83](https://github.com/rootkit-lab/xvpn/issues/83)) ([d5adf05](https://github.com/rootkit-lab/xvpn/commit/d5adf05bab96012700df4f86ed46e4c6bdd6b953))
* **client:** adiciona consumo do marketplace no cliente desktop e estatísticas no dashboard (Fase 12) ([ffdc92b](https://github.com/rootkit-lab/xvpn/commit/ffdc92bd7f954a09c7c5fdae738d23481e4c6509))
* **codespace:** canário Flask demo-* e espelho do terminal do agente ([#154](https://github.com/rootkit-lab/xvpn/issues/154)) ([93dabaf](https://github.com/rootkit-lab/xvpn/commit/93dabaf10f71c4e7911bc6fa94f732231c4e0e11))
* compartilhamento de arquivos via Samba e FileBrowser (Fase 5) ([#8](https://github.com/rootkit-lab/xvpn/issues/8)) ([97442c2](https://github.com/rootkit-lab/xvpn/commit/97442c2947feacc78aaa8ace0307c4f3c02854bf))
* fecha portal SSH, edição de TTLs, Vitest e LICENSE (Fase 15) ([#40](https://github.com/rootkit-lab/xvpn/issues/40)) ([84f5bd1](https://github.com/rootkit-lab/xvpn/commit/84f5bd103c86ff2eb219afd29299916ec3691ec5))
* plataforma ihuull com JWE e design system compartilhado ([#71](https://github.com/rootkit-lab/xvpn/issues/71)) ([377587c](https://github.com/rootkit-lab/xvpn/commit/377587c9f6f3609a87f76a042fcf213689d41413))
* **server:** abre o Welcome XCODESPACES e o playground teste ([#142](https://github.com/rootkit-lab/xvpn/issues/142)) ([a877a94](https://github.com/rootkit-lab/xvpn/commit/a877a946cb6fd4895bbf5384cbc4a2d48fff25c6))
* **server:** Actions GitHub-like no XGIT e roadmap de Issues, editor e XCODESPACES ([eae1dc2](https://github.com/rootkit-lab/xvpn/commit/eae1dc2f6232711e8cbf73c9270d97fe5699fc84))
* **server:** adiciona admin geral com RBAC (super_admin/admin/viewer/member) ([#19](https://github.com/rootkit-lab/xvpn/issues/19)) ([ed16fa5](https://github.com/rootkit-lab/xvpn/commit/ed16fa5a01cff49335fd31c4450cf1d5753e4b80))
* **server:** adiciona backups externos restic no xadmin ([#134](https://github.com/rootkit-lab/xvpn/issues/134)) ([b3525a4](https://github.com/rootkit-lab/xvpn/commit/b3525a4bb285d98e7e2cd89971a584bc15620e9a))
* **server:** adiciona codespace remoto com clone, VS Code e Docker ([#136](https://github.com/rootkit-lab/xvpn/issues/136)) ([b980399](https://github.com/rootkit-lab/xvpn/commit/b980399e4ca0aca4e7c6c2f5a2203a57361dcda1))
* **server:** adiciona compute BitLaunch e malha no xadmin ([#119](https://github.com/rootkit-lab/xvpn/issues/119)) ([75f17d3](https://github.com/rootkit-lab/xvpn/commit/75f17d39d827189473dba29f383cd1b09494db09))
* **server:** adiciona console xterm, observações e saldo BitLaunch ([#121](https://github.com/rootkit-lab/xvpn/issues/121)) ([ea0e434](https://github.com/rootkit-lab/xvpn/commit/ea0e43401acc702c35976e0a69f5733cf42b9fca))
* **server:** adiciona contas BitLaunch em Compute → Configurações ([#120](https://github.com/rootkit-lab/xvpn/issues/120)) ([24a7d21](https://github.com/rootkit-lab/xvpn/commit/24a7d211a9a58bb221a10e1557eb27b34a343aee))
* **server:** adiciona contas Unix por usuário com SFTP/Samba integrados (Fase 13) ([#23](https://github.com/rootkit-lab/xvpn/issues/23)) ([c45e568](https://github.com/rootkit-lab/xvpn/commit/c45e568e5e51ad03c7a317ec350efec3a49c9fa2))
* **server:** adiciona DNS do stack com NS e visão interna ([#122](https://github.com/rootkit-lab/xvpn/issues/122)) ([795660f](https://github.com/rootkit-lab/xvpn/commit/795660f212e43139d23b39645e579313e3d95e4b))
* **server:** adiciona dropdown de modelos e teste do assistente ([#145](https://github.com/rootkit-lab/xvpn/issues/145)) ([1ec2f26](https://github.com/rootkit-lab/xvpn/commit/1ec2f26e7adbb93556d7773bd242d5b54d78fee9))
* **server:** adiciona ENVs do codespace nas settings do XGIT ([#141](https://github.com/rootkit-lab/xvpn/issues/141)) ([a4e806f](https://github.com/rootkit-lab/xvpn/commit/a4e806f07ef366cf915bd4d6ea258e5fe0dc7c93))
* **server:** adiciona git smart HTTP em xgit.corp com branches protegidas ([#123](https://github.com/rootkit-lab/xvpn/issues/123)) ([ab3bddb](https://github.com/rootkit-lab/xvpn/commit/ab3bddbdccaed7943796dc9aab4f4ed33e62974f))
* **server:** adiciona home GitHub-like no XGIT com overview, stars e XCHAT ([#129](https://github.com/rootkit-lab/xvpn/issues/129)) ([fd4d7af](https://github.com/rootkit-lab/xvpn/commit/fd4d7af0cc22e43ba9073132ffe3e0fb4bf14abf))
* **server:** adiciona imagem ihuull/codespace e tema Dark ([#139](https://github.com/rootkit-lab/xvpn/issues/139)) ([a51c7d4](https://github.com/rootkit-lab/xvpn/commit/a51c7d43227f09d061732876065bb255ac699f74))
* **server:** adiciona Issues, PRs GitHub-like e editor Monaco no XGIT ([#131](https://github.com/rootkit-lab/xvpn/issues/131)) ([d2fc73a](https://github.com/rootkit-lab/xvpn/commit/d2fc73a14c9fcd6704c39bb26168e9e1f0a0050d))
* **server:** adiciona marketplace de programas multiplataforma (Fase 11) ([#20](https://github.com/rootkit-lab/xvpn/issues/20)) ([833fe48](https://github.com/rootkit-lab/xvpn/commit/833fe484f0e35255eb8384dc58ed3bd6eea5981e))
* **server:** adiciona merge requests com thread XCHAT e merge no xadmin ([#125](https://github.com/rootkit-lab/xvpn/issues/125)) ([5c24b06](https://github.com/rootkit-lab/xvpn/commit/5c24b06e6318c8c59f357887563abd82601aac4a))
* **server:** adiciona o assistente GLM no Settings do xadmin ([#143](https://github.com/rootkit-lab/xvpn/issues/143)) ([90bc7b8](https://github.com/rootkit-lab/xvpn/commit/90bc7b87801636664bd53b41816ae7018caf0526))
* **server:** adiciona perfil, conta do membro e tela de papéis ([#55](https://github.com/rootkit-lab/xvpn/issues/55)) ([1b43bb8](https://github.com/rootkit-lab/xvpn/commit/1b43bb89ce771ce4ac1434a63a7383174025bcb7))
* **server:** adiciona pipeline CI com runners da malha e artifacts no XDRIVER ([#126](https://github.com/rootkit-lab/xvpn/issues/126)) ([b230f7b](https://github.com/rootkit-lab/xvpn/commit/b230f7b69717e93b56b0db836ffd4cc8278a9602))
* **server:** adiciona Projects e Issues GitHub-like no XGIT ([#132](https://github.com/rootkit-lab/xvpn/issues/132)) ([90bedf6](https://github.com/rootkit-lab/xvpn/commit/90bedf68d0c04b7e2879c7177df4f51a6b22f0bf))
* **server:** adiciona projetos, membros e regras no xadmin ([#118](https://github.com/rootkit-lab/xvpn/issues/118)) ([5b3bb7c](https://github.com/rootkit-lab/xvpn/commit/5b3bb7c043a3dc0ffd64f6dd264a913a788e638c))
* **server:** adiciona XCODESPACES com IDE Monaco na intranet ([#133](https://github.com/rootkit-lab/xvpn/issues/133)) ([8efcfab](https://github.com/rootkit-lab/xvpn/commit/8efcfabad17593f31f6d6aee9f3589577d9de3c4))
* **server:** alimenta o marketplace a partir de apps/ via CI (Fase 16) ([#37](https://github.com/rootkit-lab/xvpn/issues/37)) ([5ba7620](https://github.com/rootkit-lab/xvpn/commit/5ba762095e9c65b502694206387a2fab39e509de))
* **server:** apps do catálogo públicos ou só na VPN ([#77](https://github.com/rootkit-lab/xvpn/issues/77)) ([33c9522](https://github.com/rootkit-lab/xvpn/commit/33c95228770fe2897ddca7e1fa9ea6756d0d243d))
* **server:** chat ihuull à direita com modos, modelos e identidade Git ([#148](https://github.com/rootkit-lab/xvpn/issues/148)) ([5b6b8fb](https://github.com/rootkit-lab/xvpn/commit/5b6b8fbfbf18cdaf71e92059b2df02a7ce97061f))
* **server:** demo ports para codespaces via demo-&lt;nome&gt;.corp ([#152](https://github.com/rootkit-lab/xvpn/issues/152)) ([b5bcd4a](https://github.com/rootkit-lab/xvpn/commit/b5bcd4aef0041ee9b184c06af3d515352197e9b6))
* **server:** DNS intranet e chrome padronizado dos produtos ([#89](https://github.com/rootkit-lab/xvpn/issues/89)) ([9012237](https://github.com/rootkit-lab/xvpn/commit/901223734744cec2c507f66187104764f71f6579))
* **server:** editor, viewer e extração no XDRIVER ([#114](https://github.com/rootkit-lab/xvpn/issues/114)) ([41ef16a](https://github.com/rootkit-lab/xvpn/commit/41ef16af80e554f844651da758918099a5eeff37))
* **server:** escopos de produto no admin único ([#79](https://github.com/rootkit-lab/xvpn/issues/79)) ([5e7a7b9](https://github.com/rootkit-lab/xvpn/commit/5e7a7b96cd1ea62a741907c4b35e87ae9cb4dbdc))
* **server:** estrela, comentário e repost nos posts do XGROUP ([#111](https://github.com/rootkit-lab/xvpn/issues/111)) ([987026d](https://github.com/rootkit-lab/xvpn/commit/987026d6fb445e341d61672500ae02158591c976))
* **server:** fita nos apps do catálogo e plexus no login ([#113](https://github.com/rootkit-lab/xvpn/issues/113)) ([1b96dde](https://github.com/rootkit-lab/xvpn/commit/1b96dde85fc5fbbbc2cc46cb423af7322e0ee819))
* **server:** implementa control-plane API do XVPN (Fase 2) ([#5](https://github.com/rootkit-lab/xvpn/issues/5)) ([74a2dc1](https://github.com/rootkit-lab/xvpn/commit/74a2dc18f6bc7e80f184be97fd9fef6e0ad30678))
* **server:** implementa painel web do XVPN (Fase 3) ([#6](https://github.com/rootkit-lab/xvpn/issues/6)) ([b659532](https://github.com/rootkit-lab/xvpn/commit/b659532138e0d937efdcf02bff1f7cfce4e168c1))
* **server:** login único em xauth.ihuull.com com cookie SSO ([#80](https://github.com/rootkit-lab/xvpn/issues/80)) ([c3f71f4](https://github.com/rootkit-lab/xvpn/commit/c3f71f48b81f5a0f45bf3104e1dee4bc664e46fe))
* **server:** modal de perfil com avatar e capa no XGROUP ([#109](https://github.com/rootkit-lab/xvpn/issues/109)) ([ed6eef0](https://github.com/rootkit-lab/xvpn/commit/ed6eef0a7ba4b1d68c111a278c254502a6c22810))
* **server:** move o console para xadmin.corp ([#116](https://github.com/rootkit-lab/xvpn/issues/116)) ([8698cbc](https://github.com/rootkit-lab/xvpn/commit/8698cbc2cdbfbef283403ff3668755d031eaf23d))
* **server:** orquestra serviços gerenciados e redesenha o forge como XGIT ([#127](https://github.com/rootkit-lab/xvpn/issues/127)) ([b06a03c](https://github.com/rootkit-lab/xvpn/commit/b06a03c29d190ea406aef9df1234f71a9a61ed26))
* **server:** paleta de cor no perfil e modal de status em tela cheia ([#110](https://github.com/rootkit-lab/xvpn/issues/110)) ([1cb8c45](https://github.com/rootkit-lab/xvpn/commit/1cb8c45326aacf7f6f1cd5a1754b565759fc215c))
* **server:** perfil em xgroup.ihuull.com/&lt;user&gt; e layout fullwidth ([#107](https://github.com/rootkit-lab/xvpn/issues/107)) ([3b88106](https://github.com/rootkit-lab/xvpn/commit/3b881069f77e8ef5ab53218762c7d1ae42de6afd))
* **server:** preview offline demo-* e aba Ports no XCODESPACES ([#153](https://github.com/rootkit-lab/xvpn/issues/153)) ([e563fe6](https://github.com/rootkit-lab/xvpn/commit/e563fe666763b3acc9c6247905060e7df7c6167d))
* **server:** quotas de disco por usuário no painel (Fase 15) ([#42](https://github.com/rootkit-lab/xvpn/issues/42)) ([97d7242](https://github.com/rootkit-lab/xvpn/commit/97d72429732da60ee407d3436c3a5be167595faa))
* **server:** redesenha o login SSO em split-screen ([#112](https://github.com/rootkit-lab/xvpn/issues/112)) ([94d18cd](https://github.com/rootkit-lab/xvpn/commit/94d18cdaa58fab16ed26f4ef7a9e3bed83ca9edb))
* **server:** Review, python3, espera de terminal e MCP no codespace ([#151](https://github.com/rootkit-lab/xvpn/issues/151)) ([216dc10](https://github.com/rootkit-lab/xvpn/commit/216dc10c766a7dd80a819c86c3440ea6061a924c))
* **server:** separa catálogo e ACL do marketplace ([#117](https://github.com/rootkit-lab/xvpn/issues/117)) ([290ac9b](https://github.com/rootkit-lab/xvpn/commit/290ac9b0bb8a5db65f86269d18e6db473899d16f))
* **server:** stories e presença no perfil e na timeline do XGROUP ([#108](https://github.com/rootkit-lab/xvpn/issues/108)) ([811c5ae](https://github.com/rootkit-lab/xvpn/commit/811c5ae10670fc21f8b9fc5482fef489e866742d))
* **server:** substitui o Chat nativo pelo agente ihuull ([#147](https://github.com/rootkit-lab/xvpn/issues/147)) ([0f1facd](https://github.com/rootkit-lab/xvpn/commit/0f1facd30967c4a49c4ef15d043bb6f6bd5536b4))
* **server:** torna o XGIT um app de sistema com ACL e browser de código ([#128](https://github.com/rootkit-lab/xvpn/issues/128)) ([5bfbc79](https://github.com/rootkit-lab/xvpn/commit/5bfbc79beee060b59b0a461d3dc06739bce00a80))
* **server:** trava sidebar, header e status bar no painel ([#56](https://github.com/rootkit-lab/xvpn/issues/56)) ([0e51148](https://github.com/rootkit-lab/xvpn/commit/0e511487da1814f633094742549070ad9554dcdd))
* sincroniza acesso a arquivos com o usuário da VPN (Fase 14) ([#35](https://github.com/rootkit-lab/xvpn/issues/35)) ([cf23b56](https://github.com/rootkit-lab/xvpn/commit/cf23b56b682f3a4d9cf3709907da4584b0e2e661))
* **ui:** redesign cyber azul do painel, área logada e cliente ([#25](https://github.com/rootkit-lab/xvpn/issues/25)) ([580b7cd](https://github.com/rootkit-lab/xvpn/commit/580b7cd42de3f0e9d3492dace89f50675c5a8aca))
* **web:** alinha o design system ao client e reorganiza Marketplace ([#73](https://github.com/rootkit-lab/xvpn/issues/73)) ([521f287](https://github.com/rootkit-lab/xvpn/commit/521f2873d61b64322d8a0193014cd6be164fcbbc))
* **web:** hosts de produto, xgroup Twitter e XDriver nativo ([#75](https://github.com/rootkit-lab/xvpn/issues/75)) ([aa54d45](https://github.com/rootkit-lab/xvpn/commit/aa54d45311af38ec5e351412d651b55d0c388c49))
* **web:** portal XVPN e landing do xgroup ([#78](https://github.com/rootkit-lab/xvpn/issues/78)) ([2cef77e](https://github.com/rootkit-lab/xvpn/commit/2cef77e34979ac1145bee09fec3d2b181abf63ef))
* **web:** separa painel do usuário (/app) e administração (/admin) ([#54](https://github.com/rootkit-lab/xvpn/issues/54)) ([809621f](https://github.com/rootkit-lab/xvpn/commit/809621fb9552636b5695c5cf01c352d40fab0bea))
* **web:** unifica o header ihuull em todos os portais ([#76](https://github.com/rootkit-lab/xvpn/issues/76)) ([e7c2616](https://github.com/rootkit-lab/xvpn/commit/e7c261655abe5c69197a51dcea3a05b2e4a4d972))


### Bug Fixes

* alinha sandbox systemd ao sudo do provisionador ([#45](https://github.com/rootkit-lab/xvpn/issues/45)) ([d9436aa](https://github.com/rootkit-lab/xvpn/commit/d9436aa9f12bcf6a3e4e81625b053d480d4bfe41))
* **chat:** acopla a conversa no rail direito sem overlay ([#64](https://github.com/rootkit-lab/xvpn/issues/64)) ([53e79d4](https://github.com/rootkit-lab/xvpn/commit/53e79d48c118fbfe99e244c17589c3beb6bb0591))
* **chat:** corrige áudio, câmera, paste e presença no WebSocket ([#69](https://github.com/rootkit-lab/xvpn/issues/69)) ([72ac8c7](https://github.com/rootkit-lab/xvpn/commit/72ac8c771c8aa52686539e3254ab0d4f39d4ef44))
* **codespace:** demo DNS, Ports no painel e botão Abrir ([#158](https://github.com/rootkit-lab/xvpn/issues/158)) ([03d4b1e](https://github.com/rootkit-lab/xvpn/commit/03d4b1e8ed9c08f1297999ce95b5601372692226))
* **codespace:** PTY ao vivo do agente e Flask sem hang ([#156](https://github.com/rootkit-lab/xvpn/issues/156)) ([68a3ba7](https://github.com/rootkit-lab/xvpn/commit/68a3ba777023ed93799949f19b53906d2e66ab05))
* fecha Fase 9 (bugs de enroll/revoke, rate limit, cache, mutex, CI) ([#18](https://github.com/rootkit-lab/xvpn/issues/18)) ([3f25335](https://github.com/rootkit-lab/xvpn/commit/3f25335a1c214cf93911d7e26386c2a14a8c1893))
* integra o chat na status bar e na sidebar esquerda ([#61](https://github.com/rootkit-lab/xvpn/issues/61)) ([58553f1](https://github.com/rootkit-lab/xvpn/commit/58553f1c1be5af8844d768c21abf7dceb33d22e3))
* move o chat para a sidebar direita com modal e contas ([#62](https://github.com/rootkit-lab/xvpn/issues/62)) ([aeddedc](https://github.com/rootkit-lab/xvpn/commit/aeddedc52f783d925956fa995023946c241a912b))
* **server:** aceita handoff SSO same-site sem Origin ([#101](https://github.com/rootkit-lab/xvpn/issues/101)) ([c1d5f3b](https://github.com/rootkit-lab/xvpn/commit/c1d5f3b8badea850ba19110a7401c8c536519c31))
* **server:** aceita senha da conta no clone HTTP do xgit ([#124](https://github.com/rootkit-lab/xvpn/issues/124)) ([35150e7](https://github.com/rootkit-lab/xvpn/commit/35150e7b92598dce69f5f11cb5d8b1e19be2b15f))
* **server:** coloca o chat ihuull no container direito do OpenVSCode 1.98 ([#149](https://github.com/rootkit-lab/xvpn/issues/149)) ([794581b](https://github.com/rootkit-lab/xvpn/commit/794581beee33e451515a02d8970cbe2a526a944a))
* **server:** cookie SSO vale mesmo com Bearer velho no painel ([#106](https://github.com/rootkit-lab/xvpn/issues/106)) ([7052265](https://github.com/rootkit-lab/xvpn/commit/7052265a2b7885f0c129a37a5385a565100ebd93))
* **server:** corrige escopo do include no smb.conf e endurece o gate do reload do Samba ([#31](https://github.com/rootkit-lab/xvpn/issues/31)) ([d459abb](https://github.com/rootkit-lab/xvpn/commit/d459abb29086b217e8c9865530ce3ff37a2b6c4f))
* **server:** descarta X-Forwarded-For forjado no Nginx do XVPN ([#34](https://github.com/rootkit-lab/xvpn/issues/34)) ([95671e6](https://github.com/rootkit-lab/xvpn/commit/95671e607f405390da88fcb7b98c1d57330a4249))
* **server:** handoff SSO planta o cookie no host de destino ([#100](https://github.com/rootkit-lab/xvpn/issues/100)) ([820d26e](https://github.com/rootkit-lab/xvpn/commit/820d26e4b19a265d4cc28a587430534fc6b59f4f))
* **server:** impede bypass do rate limit via X-Forwarded-For forjado ([#28](https://github.com/rootkit-lab/xvpn/issues/28)) ([be3bad1](https://github.com/rootkit-lab/xvpn/commit/be3bad1192e13fc7817d6c8928150a532efe0f4b))
* **server:** lê reasoning_content do GLM no generate commit ([#146](https://github.com/rootkit-lab/xvpn/issues/146)) ([c6a092b](https://github.com/rootkit-lab/xvpn/commit/c6a092b0d48806c23af3966a2ae794590cb578da))
* **server:** libera app vpn na loja se o peer do usuário está no ar ([#86](https://github.com/rootkit-lab/xvpn/issues/86)) ([a59aec4](https://github.com/rootkit-lab/xvpn/commit/a59aec461155f225a5dece1254afbd4a95868c28))
* **server:** mostra apps network:vpn no catálogo admin ([#85](https://github.com/rootkit-lab/xvpn/issues/85)) ([37773fc](https://github.com/rootkit-lab/xvpn/commit/37773fc1fb99998eede57216917ab7c609272619))
* **server:** mostra o form no xauth após logout em vez de tela preta ([#95](https://github.com/rootkit-lab/xvpn/issues/95)) ([8472c0d](https://github.com/rootkit-lab/xvpn/commit/8472c0d0a76f7aa8e5d088f60037bd10aaccb822))
* **server:** planta sessão no portal XVPN e separa o chrome do app ([#102](https://github.com/rootkit-lab/xvpn/issues/102)) ([9ebe732](https://github.com/rootkit-lab/xvpn/commit/9ebe7326e13268b8ab970a9e2569a4ee5c8c1b6c))
* **server:** recarrega papel do DB após JWT e melhora UX de file-access/marketplace ([#38](https://github.com/rootkit-lab/xvpn/issues/38)) ([9405a7b](https://github.com/rootkit-lab/xvpn/commit/9405a7bb0dfe057e9f61bf12117ecf7e7a8723aa))
* **server:** segue redirects HTTPS no fetch do marketplace ([#39](https://github.com/rootkit-lab/xvpn/issues/39)) ([7fa5692](https://github.com/rootkit-lab/xvpn/commit/7fa5692eb4487c7aee3ec8f9392e6f62777e8e34))
* **server:** separa o HOME do IDE do clone no codespace ([#140](https://github.com/rootkit-lab/xvpn/issues/140)) ([43ca035](https://github.com/rootkit-lab/xvpn/commit/43ca0359c23578b135f71554687b7a7b08f7ace4))
* **server:** SPA por Host — /admin só no painel XVPN ([#99](https://github.com/rootkit-lab/xvpn/issues/99)) ([79fb212](https://github.com/rootkit-lab/xvpn/commit/79fb21247683fdf21516520170c77cbc93414ec0))
* **server:** títulos por produto e escrita Samba no Drive ([#104](https://github.com/rootkit-lab/xvpn/issues/104)) ([9b07dcf](https://github.com/rootkit-lab/xvpn/commit/9b07dcf9afc1b74743978d6b8042d7744d9c5a7a))
* **server:** usa URL absoluta no generate commit do codespace ([#144](https://github.com/rootkit-lab/xvpn/issues/144)) ([c44b12f](https://github.com/rootkit-lab/xvpn/commit/c44b12f9f390724e4f8d6361d3bf3afb2f00fda2))
* split-horizon DNS no túnel e loop SSO no xauth ([#93](https://github.com/rootkit-lab/xvpn/issues/93)) ([5113c43](https://github.com/rootkit-lab/xvpn/commit/5113c43c499a4ee1b067d2852cb2551d5c30e35b))
* UI do botão/globe, botões de arquivo e docs do FileBrowser ([#51](https://github.com/rootkit-lab/xvpn/issues/51)) ([839b7c7](https://github.com/rootkit-lab/xvpn/commit/839b7c71a76e9fa6a70bfb1aa33c36389ee6d0d1))
* **web:** abre o codespace remoto no VS Code, não no Monaco ([#137](https://github.com/rootkit-lab/xvpn/issues/137)) ([5967e2e](https://github.com/rootkit-lab/xvpn/commit/5967e2e812201f23d12beaad431a93e184dc11c2))
* **web:** carrega o Sass do design system fora do pipeline do Tailwind ([#74](https://github.com/rootkit-lab/xvpn/issues/74)) ([9af006f](https://github.com/rootkit-lab/xvpn/commit/9af006f2ed37b543fab6a85683a7bc813b3a2942))

## Changelog — xvpn-server

Changelog do componente `server`, mantido automaticamente pelo [release-please](https://github.com/googleapis/release-please) a partir da Fase 2. Ver [`../CHANGELOG.md`](../CHANGELOG.md) para mudanças "de projeto" que não pertencem a um componente específico.

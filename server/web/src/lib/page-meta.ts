
export type PageMeta = {
  kicker: string
  title: string
  description: string
}

/** Meta do host xportal — evita colidir com `/` do produto XVPN (Início). */
const PORTAL_PAGES: { prefix: string; exact?: boolean; meta: PageMeta }[] = [
  {
    prefix: '/xec2/launch',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'Launch an instance',
      description: 'Wizard de lançamento XEC2 — AMI, tipo, key pair e user-data.',
    },
  },
  {
    prefix: '/xec2',
    meta: {
      kicker: 'XPORTAL',
      title: 'XEC2',
      description: 'Máquinas virtuais KVM do cliente (planos, imagens, start/stop).',
    },
  },
  {
    prefix: '/xcontainers/launch',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'Launch a container',
      description: 'Wizard de lançamento XContainers — imagem, rede, limites e env.',
    },
  },
  {
    prefix: '/xcontainers',
    meta: {
      kicker: 'XPORTAL',
      title: 'XContainers',
      description: 'Containers Docker do cliente — console estilo EC2.',
    },
  },
  {
    prefix: '/services',
    meta: {
      kicker: 'XPORTAL',
      title: 'Serviços',
      description: 'Serviços geridos: XMongoDB, XRedis, XPostgres, XMQ, XLB.',
    },
  },
  {
    prefix: '/billing',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'Faturas',
      description: 'Facturação do cliente — stub até 2027-Q1.',
    },
  },
  {
    prefix: '/devices',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'VPN',
      description: 'Peers WireGuard da conta comercial.',
    },
  },
  {
    prefix: '/account',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'Conta',
      description: 'Dados do cliente e papel na membership.',
    },
  },
  {
    prefix: '/',
    exact: true,
    meta: {
      kicker: 'XPORTAL',
      title: 'Visão geral',
      description: 'Produtos e recursos da conta — uso vs limite do plano.',
    },
  },
]

const USER_PAGES: { prefix: string; exact?: boolean; meta: PageMeta }[] = [
  {
    prefix: '/my/login',
    meta: {
      kicker: 'ihuull',
      title: 'Entrar',
      description: 'SSO ihuull — cookie de sessão no domínio.',
    },
  },
  {
    prefix: '/login',
    exact: true,
    meta: {
      kicker: 'ihuull',
      title: 'Entrar',
      description: 'SSO ihuull — cookie de sessão no domínio.',
    },
  },
  {
    prefix: '/repositories',
    meta: {
      kicker: 'XGIT',
      title: 'Repositórios',
      description: 'Repositórios do usuário logado em xgit.corp.',
    },
  },
  {
    prefix: '/projects',
    meta: {
      kicker: 'XGIT',
      title: 'Projects',
      description: 'Projects de perfil e boards de repositórios — multi-view (board, table, list).',
    },
  },
  {
    prefix: '/packages',
    exact: true,
    meta: {
      kicker: 'XGIT',
      title: 'Packages',
      description: 'Registry npm/PyPI/generic em xgit.corp no path <org>/<slug>. Maven/NuGet/RubyGems na Fase 59.',
    },
  },
  {
    prefix: '/stars',
    exact: true,
    meta: {
      kicker: 'XGIT',
      title: 'Stars',
      description: 'Repositórios marcados com estrela.',
    },
  },
  {
    prefix: '/settings/ssh',
    meta: {
      kicker: 'XGIT',
      title: 'SSH and GPG keys',
      description: 'Chaves SSH para git@xgit.corp.ihuull.com.',
    },
  },
  {
    prefix: '/my/profile',
    meta: {
      kicker: 'xvpn',
      title: 'Perfil',
      description: 'Como a conta aparece no XVPN — só leitura. Senha e chave SSH ficam em Editar conta.',
    },
  },
  {
    prefix: '/my/account',
    meta: {
      kicker: 'xvpn',
      title: 'Editar minha conta',
      description: 'Troque a senha do painel e a chave SSH extra. Nome e papel só um administrador altera.',
    },
  },
  {
    prefix: '/my/files',
    meta: {
      kicker: 'apps',
      title: 'XDRIVER',
      description: 'Drive nativo em xdriver.corp.ihuull.com — só na VPN. Sem host público.',
    },
  },
  {
    prefix: '/my/marketplace',
    meta: {
      kicker: 'xvpn',
      title: 'Marketplace',
      description: 'Loja em marketplace.ihuull.com. Confira o SHA-256 antes de instalar.',
    },
  },
  {
    prefix: '/my/devices',
    meta: {
      kicker: 'xvpn',
      title: 'Dispositivos',
      description: 'Registre notebooks e celulares na VPN: gere um convite aqui e cole no app desktop XVPN.',
    },
  },
  {
    prefix: '/my',
    exact: true,
    meta: {
      kicker: 'xvpn',
      title: 'Início',
      description: 'Portal do produto — status da VPN, download do cliente e atalhos.',
    },
  },
  {
    prefix: '/',
    exact: true,
    meta: {
      kicker: 'xvpn',
      title: 'Início',
      description: 'Portal do produto — status da VPN, download do cliente e atalhos.',
    },
  },
]

const ADMIN_PAGES: { prefix: string; exact?: boolean; meta: PageMeta }[] = [
  {
    prefix: '/admin/login',
    meta: {
      kicker: 'ihuull',
      title: 'Entrar',
      description: 'SSO ihuull — cookie de sessão no domínio.',
    },
  },
  {
    prefix: '/admin/users',
    meta: {
      kicker: 'IAM',
      title: 'Usuários',
      description: 'Contas, papéis e escopo de produtos (products: […]).',
    },
  },
  {
    prefix: '/admin/rbac',
    meta: {
      kicker: 'IAM',
      title: 'Papéis',
      description: 'Identidade de plataforma. ACL da loja e membros de repo são listas outras — ver as quatro camadas.',
    },
  },
  {
    prefix: '/admin/devices',
    meta: {
      kicker: 'XVPN',
      title: 'Dispositivos',
      description: 'Peers WireGuard cadastrados no servidor.',
    },
  },
  {
    prefix: '/admin/shares',
    meta: {
      kicker: 'XDRIVER',
      title: 'Shares e Drive',
      description: 'Samba + Drive nativo (xdriver.corp) — só na VPN.',
    },
  },
  {
    prefix: '/admin/clients/waitlist',
    meta: {
      kicker: 'CLIENTES',
      title: 'Lista de espera',
      description: 'Pedidos de acesso aguardando aprovação.',
    },
  },
  {
    prefix: '/admin/clients/list',
    meta: {
      kicker: 'CLIENTES',
      title: 'Clientes',
      description: 'Contas comerciais, plano e rede /26.',
    },
  },
  {
    prefix: '/admin/clients/settings',
    meta: {
      kicker: 'CLIENTES',
      title: 'Configurações',
      description: 'Política do back office comercial.',
    },
  },
  {
    prefix: '/admin/clients',
    exact: true,
    meta: {
      kicker: 'CLIENTES',
      title: 'Dashboard',
      description: 'Prospects, activos e churn.',
    },
  },
  {
    prefix: '/admin/clients',
    meta: {
      kicker: 'CLIENTES',
      title: 'Cliente',
      description: 'Detalhe da conta comercial.',
    },
  },
  {
    prefix: '/admin/plans/list',
    meta: {
      kicker: 'PLANOS',
      title: 'Planos',
      description: 'CRUD de planos e entitlements.',
    },
  },
  {
    prefix: '/admin/plans/settings',
    meta: {
      kicker: 'PLANOS',
      title: 'Configurações',
      description: 'Política de planos.',
    },
  },
  {
    prefix: '/admin/plans',
    exact: true,
    meta: {
      kicker: 'PLANOS',
      title: 'Dashboard',
      description: 'Planos e entitlements comerciais.',
    },
  },
  {
    prefix: '/admin/billing/invoices',
    meta: {
      kicker: 'BILLING',
      title: 'Faturas',
      description: 'Stub até 2027-Q1 (#57).',
    },
  },
  {
    prefix: '/admin/billing/settings',
    meta: {
      kicker: 'BILLING',
      title: 'Configurações',
      description: 'Política de facturação.',
    },
  },
  {
    prefix: '/admin/billing',
    exact: true,
    meta: {
      kicker: 'BILLING',
      title: 'Dashboard',
      description: 'Facturação — stub navegável.',
    },
  },
  {
    prefix: '/admin/iam/service-accounts/',
    meta: {
      kicker: 'IAM',
      title: 'Service account',
      description: 'ApiKeys: criar, rodar e revogar (secret uma vez).',
    },
  },
  {
    prefix: '/admin/iam/service-accounts',
    exact: true,
    meta: {
      kicker: 'IAM',
      title: 'Service accounts',
      description: 'Contas de máquina e ApiKeys para CI/bots.',
    },
  },
  {
    prefix: '/admin/iam/settings',
    meta: {
      kicker: 'IAM',
      title: 'Configurações',
      description: 'Política de sessão e convites.',
    },
  },
  {
    prefix: '/admin/iam',
    exact: true,
    meta: {
      kicker: 'IAM',
      title: 'Dashboard',
      description: 'Identidade, papéis e auditoria.',
    },
  },
  {
    prefix: '/admin/waitlist',
    meta: {
      kicker: 'CLIENTES',
      title: 'Lista de espera',
      description: 'Redireciona para /admin/clients/waitlist.',
    },
  },
  {
    prefix: '/admin/xgit/settings',
    meta: {
      kicker: 'XGIT',
      title: 'Configurações',
      description: 'Visibility/network padrão, quem cria repositório e clone só em xgit.corp.',
    },
  },
  {
    prefix: '/admin/xgit/repos',
    meta: {
      kicker: 'XGIT',
      title: 'Repositórios',
      description: 'Forge: no xadmin lista todos os repos; em xgit.corp só os do membro. ACL do app no Marketplace.',
    },
  },
  {
    prefix: '/admin/xgit',
    exact: true,
    meta: {
      kicker: 'XGIT',
      title: 'Dashboard',
      description: 'Resumo do forge no xadmin — atalhos para repositórios e configurações.',
    },
  },
  {
    prefix: '/admin/xgit',
    meta: {
      kicker: 'XGIT',
      title: 'Repositório',
      description: 'Forge: código, issues, PRs e settings do projeto.',
    },
  },
  {
    prefix: '/admin/projects',
    meta: {
      kicker: 'XGIT',
      title: 'Repositórios',
      description: 'Redireciona para /admin/xgit/repos.',
    },
  },
  {
    prefix: '/admin/compute/settings',
    meta: {
      kicker: 'Compute',
      title: 'Configurações',
      description: 'Contas BitLaunch (e-mail + API), saldo e recarga cripto. Token só no VPS.',
    },
  },
  {
    prefix: '/admin/compute',
    exact: true,
    meta: {
      kicker: 'Compute',
      title: 'Dashboard',
      description: 'Resumo da malha — servidores e settings.',
    },
  },
  {
    prefix: '/admin/xec2',
    meta: {
      kicker: 'XEC2',
      title: 'VMs KVM',
      description: 'Instâncias KVM, planos, quotas e security groups.',
    },
  },
  {
    prefix: '/admin/xpostgres',
    meta: {
      kicker: 'XPOSTGRES',
      title: 'PostgreSQL gerido',
      description: 'Instâncias PostgreSQL 16 na malha (bind wg0/loopback).',
    },
  },
  {
    prefix: '/admin/xmongodb',
    meta: {
      kicker: 'XMONGODB',
      title: 'MongoDB gerido',
      description: 'Instâncias Mongo na malha (bind wg0/loopback). Não é o control-plane.',
    },
  },
  {
    prefix: '/admin/xredis',
    meta: {
      kicker: 'XREDIS',
      title: 'Redis gerido',
      description: 'Caches Redis na malha.',
    },
  },
  {
    prefix: '/admin/xmq',
    meta: {
      kicker: 'XMQ',
      title: 'RabbitMQ gerido',
      description: 'Filas RabbitMQ na malha.',
    },
  },
  {
    prefix: '/admin/xlb',
    meta: {
      kicker: 'XLB',
      title: 'Load Balancer',
      description: 'LBs internos na overlay.',
    },
  },
  {
    prefix: '/admin/services',
    meta: {
      kicker: 'Serviços',
      title: 'Instância',
      description:
        'Detalhe de Mongo/Redis/Rabbit/LB. Bind só wg0/loopback. Sem 27017 do control-plane.',
    },
  },
  {
    prefix: '/admin/networks',
    meta: {
      kicker: 'XVPN',
      title: 'Redes',
      description: 'Overlay: infra 10.66.66.0/24, users 10.66.80.0/24, custom no pool /20. Sem legado.',
    },
  },
  {
    prefix: '/admin/servers',
    meta: {
      kicker: 'Compute',
      title: 'Servidores',
      description: 'Malha: BitLaunch + cadastro manual (nó data). Console xterm e observações no detalhe. Hosts externos só inventário.',
    },
  },
  {
    prefix: '/admin/xcontainers/settings',
    meta: {
      kicker: 'XCONTAINERS',
      title: 'Configurações',
      description: 'Quotas, allowlist e service token LLM.',
    },
  },
  {
    prefix: '/admin/xcontainers/instances',
    meta: {
      kicker: 'XCONTAINERS',
      title: 'Instâncias',
      description: 'Containers Docker (Ubuntu allowlist) com FQDN nome.container.ihuull.com. CLI xa.',
    },
  },
  {
    prefix: '/admin/xcontainers',
    exact: true,
    meta: {
      kicker: 'XCONTAINERS',
      title: 'Dashboard',
      description: 'Resumo de containers — instâncias e settings.',
    },
  },
  {
    prefix: '/admin/xcontainers',
    meta: {
      kicker: 'XCONTAINERS',
      title: 'Instâncias',
      description: 'Containers Docker (Ubuntu allowlist) com FQDN nome.container.ihuull.com. CLI xa.',
    },
  },
  {
    prefix: '/admin/marketplace/acl',
    meta: {
      kicker: 'Marketplace',
      title: 'ACL da loja',
      description: 'Quem vê/baixa um app restricted (AppAccess). Não concede clone nem papel de plataforma.',
    },
  },
  {
    prefix: '/admin/marketplace/catalog',
    meta: {
      kicker: 'Marketplace',
      title: 'Catálogo',
      description: 'Espelho de apps/*/marketplace.yaml — kind, network, versões e assets.',
    },
  },
  {
    prefix: '/admin/marketplace',
    meta: {
      kicker: 'Marketplace',
      title: 'Catálogo',
      description: 'Espelho de apps/*/marketplace.yaml — kind, network, versões e assets.',
    },
  },
  {
    prefix: '/admin/xdriver',
    meta: {
      kicker: 'XDRIVER',
      title: 'Dashboard',
      description: 'Shares Samba e Drive — só na overlay.',
    },
  },
  {
    prefix: '/admin/dns/dashboard',
    meta: {
      kicker: 'DNS',
      title: 'Dashboard',
      description: 'Intranet corp e zonas públicas.',
    },
  },
  {
    prefix: '/admin/models',
    meta: {
      kicker: 'XVPN',
      title: 'Models',
      description: 'Catálogo multi-provedor de APIs LLM. Keys só no VPS.',
    },
  },
  {
    prefix: '/admin/settings',
    meta: {
      kicker: 'XVPN',
      title: 'Gerais',
      description: 'Rede WireGuard (somente leitura), assistente XCODESPACES e TTLs de convite/sessão.',
    },
  },
  {
    prefix: '/admin/backups',
    meta: {
      kicker: 'XVPN',
      title: 'Backups',
      description: 'Destinos off-site (restic + rclone). Credenciais só no VPS. Dry-run e último job.',
    },
  },
  {
    prefix: '/admin/dns/settings',
    meta: {
      kicker: 'DNS',
      title: 'Configurações',
      description: 'Contas Cloudflare. Token só no VPS. Nameservers do stack saem daqui.',
    },
  },
  {
    prefix: '/admin/dns/public',
    meta: {
      kicker: 'DNS',
      title: 'Zonas públicas',
      description: 'Domínios do stack. NS no registrador. Visão interna no dnsmasq.',
    },
  },
  {
    prefix: '/admin/dns',
    meta: {
      kicker: 'DNS',
      title: 'DNS intranet',
      description: 'Zona corp.ihuull.com no dnsmasq (10.66.66.1:53, só wg0).',
    },
  },
  {
    prefix: '/admin/audit',
    meta: {
      kicker: 'IAM',
      title: 'Auditoria',
      description: 'Últimas ações administrativas registradas no servidor.',
    },
  },
  {
    prefix: '/admin',
    exact: true,
    meta: {
      kicker: 'XVPN',
      title: 'Dashboard',
      description: 'Visão geral da VPN em tempo real.',
    },
  },
]


function matchMeta(pathname: string, table: { prefix: string; exact?: boolean; meta: PageMeta }[]): PageMeta | null {
  for (const row of table) {
    if (row.exact) {
      if (pathname === row.prefix) return row.meta
      continue
    }
    if (pathname === row.prefix || pathname.startsWith(`${row.prefix}/`)) return row.meta
  }
  return null
}

export function pageMetaForPath(pathname: string, hostname?: string): PageMeta {
  const host =
    hostname ?? (typeof window !== 'undefined' ? window.location.hostname : '')
  // Lazy import avoided: productKind is tiny and host-only.
  const isPortal =
    host === 'xportal.ihuull.com' ||
    host === 'xportal.corp.ihuull.com' ||
    host === 'xportal.localhost' ||
    host === 'xportal.corp.localhost'

  if (isPortal) {
    return (
      matchMeta(pathname, PORTAL_PAGES) ?? {
        kicker: 'XPORTAL',
        title: '',
        description: '',
      }
    )
  }

  if (pathname.includes('/actions/new')) {
    return {
      kicker: 'XGIT',
      title: 'New workflow',
      description: 'Galeria de templates de CI no estilo GitHub Actions (Fase 42.2).',
    }
  }
  if (/\/actions(\/|$)/.test(pathname) && !pathname.startsWith('/admin/audit')) {
    return {
      kicker: 'XGIT',
      title: 'Actions',
      description: 'Runs e workflows do repositório no XGIT.',
    }
  }
  if (pathname.startsWith('/admin')) {
    return (
      matchMeta(pathname, ADMIN_PAGES) ?? {
        kicker: 'Administração',
        title: 'Painel',
        description: '',
      }
    )
  }
  return (
    matchMeta(pathname, USER_PAGES) ?? {
      kicker: 'xvpn',
      title: '',
      description: '',
    }
  )
}

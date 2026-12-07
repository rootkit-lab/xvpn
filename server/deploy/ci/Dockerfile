# Imagem CI para nektos/act (Fase 71.1).
# Toolchain bakeada — espelha o que .github/workflows/ci.yml instalava por job.
# Inclui o `xg` (origem rootkit-lab/x-cli) assado em /usr/local/bin, para a CI não
# precisar compilá-lo por job nem manter espelho no monorepo (issue #184).
# Antes do build, gere o binário: ./server/deploy/ci/bake-xg.sh  (cria server/deploy/ci/bin/xg)
# Build (raiz do monorepo):
#   ./server/deploy/ci/bake-xg.sh
#   docker build -f server/deploy/ci/Dockerfile -t registry.corp.ihuull.com/xcorp/xvpn:ci-<tag> .
# Push: ./server/deploy/ci/build-push.sh <tag>
FROM ubuntu:24.04

ARG GO_VER=1.25.0
ARG NODE_VER=22.18.0
ARG TASK_VER=v3.52.0
ARG WAILS_VER=v3.0.0-alpha2.119

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
      ca-certificates curl git build-essential \
      libgtk-3-dev libwebkit2gtk-4.1-dev libgtk-4-dev libwebkitgtk-6.0-dev \
      python3 python3-yaml \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" | tar -C /usr/local -xz \
    && curl -fsSL "https://nodejs.org/dist/v${NODE_VER}/node-v${NODE_VER}-linux-x64.tar.xz" \
      | tar -C /usr/local -xJ \
    && ln -sf "/usr/local/node-v${NODE_VER}-linux-x64/bin/node" /usr/local/bin/node \
    && ln -sf "/usr/local/node-v${NODE_VER}-linux-x64/bin/npm" /usr/local/bin/npm \
    && ln -sf "/usr/local/node-v${NODE_VER}-linux-x64/bin/npx" /usr/local/bin/npx

ENV PATH="/usr/local/go/bin:/usr/local/node-v${NODE_VER}-linux-x64/bin:/root/go/bin:${PATH}" \
    GOPATH=/root/go \
    GOPROXY=https://proxy.golang.org,direct \
    CGO_ENABLED=1

RUN go install "github.com/go-task/task/v3/cmd/task@${TASK_VER}" \
    && go install "github.com/wailsapp/wails/v3/cmd/wails3@${WAILS_VER}"

# xg assado na imagem (origem rootkit-lab/x-cli; gerado por bake-xg.sh, gitignored).
COPY server/deploy/ci/bin/xg /usr/local/bin/xg
RUN chmod 0755 /usr/local/bin/xg

WORKDIR /tmp/xvpn-ci
RUN go version && node -v && npm -v && task --version && wails3 version && xg --help >/dev/null

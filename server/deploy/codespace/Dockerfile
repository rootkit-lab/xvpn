# Imagem de desenvolvimento do XCODESPACES (Fase 51).
# Build + push (host do runner/control — issue #79):
#   ./server/deploy/codespace/build-push.sh [tag]
# Equivalente local:
#   docker build -f server/deploy/codespace/Dockerfile -t ihuull/codespace:1.98.2 .
# Sem Docker Engine / docker.sock / privileged **dentro** do codespace.
FROM gitpod/openvscode-server:1.98.2

ARG GO_VER=1.25.0
ARG NODE_VER=22.18.0

USER root
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git build-essential ripgrep iproute2 python3 python3-flask \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" | tar -C /usr/local -xz \
    && curl -fsSL "https://nodejs.org/dist/v${NODE_VER}/node-v${NODE_VER}-linux-x64.tar.xz" \
      | tar -C /usr/local -xJ \
    && ln -s "/usr/local/node-v${NODE_VER}-linux-x64/bin/node" /usr/local/bin/node \
    && ln -s "/usr/local/node-v${NODE_VER}-linux-x64/bin/npm" /usr/local/bin/npm \
    && ln -s "/usr/local/node-v${NODE_VER}-linux-x64/bin/npx" /usr/local/bin/npx

ENV PATH="/usr/local/go/bin:/usr/local/node-v${NODE_VER}-linux-x64/bin:${PATH}" \
    GOPATH=/home/workspace/go \
    GOPROXY=https://proxy.golang.org,direct

COPY shared/vscode-theme /home/.openvscode-server/extensions/ihuull.theme-0.1.0
COPY server/deploy/codespace/machine-settings.json /home/.openvscode-server/data/Machine/settings.json
COPY server/deploy/codespace/gitignore-global /tmp/ihuull-gitignore
RUN if [ -f /home/.openvscode-server/product.json ]; then \
      node -e 'const fs=require("fs"); const p="/home/.openvscode-server/product.json"; const j=JSON.parse(fs.readFileSync(p,"utf8")); j.chat=Object.assign({},j.chat,{disableAIFeatures:true}); fs.writeFileSync(p, JSON.stringify(j));'; \
    fi
RUN mkdir -p /home/workspace/.config/git /home/.openvscode-server/data/Machine \
    && cp /tmp/ihuull-gitignore /home/workspace/.config/git/ignore \
    && printf '[core]\n\texcludesFile = ~/.config/git/ignore\n' > /home/workspace/.gitconfig \
    && chown -R 1000:1000 \
      /home/.openvscode-server/extensions/ihuull.theme-0.1.0 \
      /home/.openvscode-server/data \
      /home/workspace/.config \
      /home/workspace/.gitconfig

COPY server/deploy/codespace/xcs-analyze /tmp/xcs-analyze
COPY server/deploy/codespace/xcs-detect /tmp/xcs-detect
COPY server/deploy/codespace/install-ovsx.sh /tmp/install-ovsx.sh
RUN chmod +x /tmp/install-ovsx.sh \
    && cd /tmp/xcs-analyze && /usr/local/go/bin/go test ./... \
    && /usr/local/go/bin/go build -trimpath -o /usr/local/bin/xcs-analyze . \
    && rm -rf /tmp/xcs-analyze \
    && cd /tmp/xcs-detect && /usr/local/go/bin/go test ./... \
    && /usr/local/go/bin/go build -trimpath -o /usr/local/bin/xcs-detect . \
    && rm -rf /tmp/xcs-detect

# A imagem-base injeta --without-connection-token no ENTRYPOINT; o proxy exige token.
USER 1000
RUN bash /tmp/install-ovsx.sh

# Extensão + patch da auxiliary bar por último: não invalida o cache do Open VSX.
USER root
COPY shared/vscode-codespace /home/.openvscode-server/extensions/ihuull.codespace-0.1.0
COPY server/deploy/codespace/patch-auxiliary-bar.js /tmp/patch-auxiliary-bar.js
RUN node /tmp/patch-auxiliary-bar.js \
    && chown -R 1000:1000 /home/.openvscode-server/extensions/ihuull.codespace-0.1.0
USER 1000
ENTRYPOINT ["/home/.openvscode-server/bin/openvscode-server"]

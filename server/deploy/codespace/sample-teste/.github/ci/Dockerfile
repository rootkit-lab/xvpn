# Imagem CI mínima para xcorp/teste (Python + Go + Node leve, Fase 71.2).
FROM ubuntu:22.04

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl git python3 python3-pip python3-venv \
    golang-go nodejs npm \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /workspace

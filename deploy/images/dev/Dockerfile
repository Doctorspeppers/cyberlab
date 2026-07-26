# Estação de desenvolvimento para acompanhar aluno programando.
#
#   docker build -t cyberlab/dev:1 deploy/images/dev
#
# Por que roda como root: o provisionador cria os containers com
# `no-new-privileges`, que desliga setuid e portanto inutiliza o `sudo`. Um
# `sudo` presente e quebrado confunde mais que a ausência dele, e sem poder
# instalar pacote o aluno trava no primeiro `pip install`. Como o container é
# descartável e a rede do lab é isolada por padrão, root aqui é escolha
# consciente, não descuido.

FROM ubuntu:24.04

ARG DEBIAN_FRONTEND=noninteractive
ARG GO_VERSION=1.26.5
ARG NODE_MAJOR=24

# --- base do sistema e ferramentas de linha de comando ---------------------
RUN apt-get update && apt-get install -y --no-install-recommends \
    # essenciais
    ca-certificates curl wget gnupg git git-lfs \
    build-essential pkg-config cmake \
    # editores: nano para quem está começando, vim para quem já tem o hábito
    nano vim \
    # navegar e inspecionar
    less tree jq htop tmux ripgrep fd-find bat unzip zip \
    # rede, que aula de desenvolvimento usa mais do que parece
    iproute2 iputils-ping dnsutils netcat-openbsd openssh-client \
    # Python já vem no Ubuntu, mas não o pip nem o venv
    python3 python3-pip python3-venv python3-dev \
    # clientes de banco, para conversar com o serviço ao lado
    sqlite3 postgresql-client default-mysql-client redis-tools \
    && rm -rf /var/lib/apt/lists/*

# No Ubuntu os dois vêm com nome alternativo para não colidir com outros
# pacotes; os atalhos evitam a pergunta "por que fd não existe".
RUN ln -sf /usr/bin/fdfind /usr/local/bin/fd && \
    ln -sf /usr/bin/batcat /usr/local/bin/bat

# --- Node.js pelo repositório oficial -------------------------------------
# O Node do Ubuntu fica versões atrás; numa aula de desenvolvimento web isso
# significa aluno batendo em recurso de linguagem que o runtime não tem.
RUN curl -fsSL https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key \
      | gpg --dearmor -o /usr/share/keyrings/nodesource.gpg && \
    echo "deb [signed-by=/usr/share/keyrings/nodesource.gpg] https://deb.nodesource.com/node_${NODE_MAJOR}.x nodistro main" \
      > /etc/apt/sources.list.d/nodesource.list && \
    apt-get update && apt-get install -y --no-install-recommends nodejs && \
    rm -rf /var/lib/apt/lists/* && \
    npm install -g npm@latest pnpm

# --- Go pelo tarball oficial ----------------------------------------------
# O Go do apt também atrasa, e aqui a versão importa: o próprio CyberLab exige
# 1.26.
RUN arch="$(dpkg --print-architecture)" && \
    case "$arch" in \
      amd64) goarch=amd64 ;; \
      arm64) goarch=arm64 ;; \
      *) echo "arquitetura não suportada: $arch" >&2; exit 1 ;; \
    esac && \
    curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${goarch}.tar.gz" -o /tmp/go.tgz && \
    tar -C /usr/local -xzf /tmp/go.tgz && \
    rm /tmp/go.tgz

ENV PATH="/usr/local/go/bin:/root/go/bin:${PATH}" \
    GOPATH="/root/go" \
    # pip no Ubuntu 24.04 recusa instalar fora de venv (PEP 668). Num container
    # descartável isso só atrapalha: o aluno perde a aula lendo o erro.
    PIP_BREAK_SYSTEM_PACKAGES=1 \
    # Sem isto o npm avisa a cada comando que não achou onde escrever cache.
    npm_config_cache=/root/.npm

# --- conveniências de ambiente --------------------------------------------
WORKDIR /root/projeto

# Prompt com host e diretório: quem acompanha por terminal compartilhado
# precisa saber de onde vem a saída.
RUN printf '%s\n' \
    'export PS1="\[\e[1;32m\]\u@\h\[\e[0m\]:\[\e[1;34m\]\w\[\e[0m\]\$ "' \
    'alias ll="ls -lah"' \
    'alias gs="git status"' \
    >> /root/.bashrc

# Git sem identidade configurada falha no primeiro commit com um erro que
# desvia a aula. Um padrão local evita isso, e o aluno sobrescreve se quiser.
RUN git config --global user.name "Aluno CyberLab" && \
    git config --global user.email "aluno@cyberlab.local" && \
    git config --global init.defaultBranch main && \
    git config --global --add safe.directory '*'

# O provisionador cria o container com TTY e stdin abertos, então o shell
# segura o processo em pé esperando o exec.
CMD ["/bin/bash"]

# O painel é compilado aqui dentro para que a imagem não dependa de alguém ter
# rodado `npm run build` antes — um clone limpo produz a mesma imagem.
FROM node:24-alpine AS web

WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY web/ ./
RUN npm run build

# Build estático: modernc.org/sqlite é Go puro, então CGO_ENABLED=0 vale para
# todo o binário e a imagem final não precisa de libc.
FROM golang:1.26-alpine AS build

WORKDIR /src

# As dependências mudam menos que o código; camada separada aproveita o cache.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /web/dist ./web/dist

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
        -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/ ./cmd/...

FROM alpine:3.22

# ca-certificates para falar com a API da Cloudflare; tzdata para os carimbos
# de tempo do reaper baterem com o fuso configurado.
RUN apk add --no-cache ca-certificates tzdata curl \
    && adduser -D -u 10001 cyberlab \
    && mkdir -p /data /etc/traefik/dynamic \
    && chown cyberlab:cyberlab /data /etc/traefik/dynamic

COPY --from=build /out/cyberlabd     /usr/local/bin/cyberlabd
COPY --from=build /out/cyberlab      /usr/local/bin/cyberlab
COPY --from=build /out/cyberlab-ssh  /usr/local/bin/cyberlab-ssh
# --chown é necessário: os arquivos em templates/ no repo têm permissão de
# grupo restrita (só deploy:cyberlab no host, 660/770 — parte do isolamento
# por projeto do host de produção), então uma COPY sem --chown os traz para
# a imagem como root:root com o mesmo modo, ilegível pelo usuário `cyberlab`
# (uid 10001, sem grupo em comum) que roda o processo — LoadCatalog falha
# com "nenhum template encontrado" (confirmado empiricamente 2026-08-15: só
# aparece num rebuild feito depois que a permissão do host foi apertada; a
# imagem já rodando antes disso tinha sua própria cópia, feita quando os
# arquivos ainda eram legíveis, e não sentia o problema).
COPY --chown=cyberlab:cyberlab templates/ /templates/

# O processo não precisa de root: o acesso ao Docker vem do socket montado,
# cujo grupo é ajustado pelo compose.
USER cyberlab
WORKDIR /data

ENV CYBERLAB_ADDR=0.0.0.0:8080 \
    CYBERLAB_DB=/data/cyberlab.db \
    CYBERLAB_TEMPLATES=/templates \
    CYBERLAB_SSH_HOSTKEY=/data/ssh_host_ed25519_key

EXPOSE 8080 2222

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["cyberlabd"]

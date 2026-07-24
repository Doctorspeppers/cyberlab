# Build estático: modernc.org/sqlite é Go puro, então CGO_ENABLED=0 vale para
# todo o binário e a imagem final não precisa de libc.
FROM golang:1.26-alpine AS build

WORKDIR /src

# As dependências mudam menos que o código; camada separada aproveita o cache.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
        -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/cyberlabd ./cmd/cyberlabd

FROM alpine:3.22

# ca-certificates para falar com a API da Cloudflare; tzdata para os carimbos
# de tempo do reaper baterem com o fuso configurado.
RUN apk add --no-cache ca-certificates tzdata curl \
    && adduser -D -u 10001 cyberlab \
    && mkdir -p /data && chown cyberlab:cyberlab /data

COPY --from=build /out/cyberlabd /usr/local/bin/cyberlabd

# O processo não precisa de root: o acesso ao Docker vem do socket montado,
# cujo grupo é ajustado pelo compose.
USER cyberlab
WORKDIR /data

ENV CYBERLAB_ADDR=0.0.0.0:8080 \
    CYBERLAB_DB=/data/cyberlab.db

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["cyberlabd"]

# CyberLab

Plataforma para provisionar ambientes de laboratório de cibersegurança sobre Docker, usada para dar aulas práticas a uma turma.

O instrutor escolhe um template do catálogo e cada aluno recebe, em segundos, um ambiente isolado e idêntico — com topologia de rede visível, terminal no navegador e acesso SSH pronto para copiar.

## Estado atual

**Fases 0 a 4 concluídas.** A plataforma já provisiona labs, tem painel com topologia interativa, terminal no navegador e bastion SSH funcionando.

Falta a **fase 5** (exposição de serviços via Traefik e sidecar) e a **fase 6** (deploy no VPS).

## Como rodar

Requer Go 1.26+, Node 20+ e Docker com o usuário no grupo `docker`.

```bash
cp .env.example .env
make all                       # compila o painel e os binários
./bin/cyberlab user add voce@exemplo.com -papel instructor
./bin/cyberlab passwd voce@exemplo.com
./bin/cyberlabd                # painel em http://127.0.0.1:8080
```

Em outro terminal, para o acesso SSH:

```bash
./bin/cyberlab-ssh             # bastion em 0.0.0.0:2222
```

Pelo compose, que é como roda em produção:

```bash
export DOCKER_GID=$(getent group docker | cut -d: -f3)
docker compose up -d --build
```

O `/healthz` confirma as duas dependências duras — banco e daemon Docker — e devolve `503` se qualquer uma falhar:

```json
{"status":"ok","version":"dev","checks":{"database":"ok","docker":"ok"},"docker_version":"29.1.3"}
```

## Acesso aos containers

Duas portas de entrada, um caminho de código só (`internal/execstream`), o que garante que a checagem de autorização é a mesma nos dois:

- **Terminal no navegador** — botão em cada host na página do lab.
- **SSH pelo bastion** — o destino vai no nome de usuário:

```bash
ssh -p 2222 a1b2c3-kali@labs.exemplo.com    # direto no nó
ssh -p 2222 voce@labs.exemplo.com           # menu com seus labs
```

Nenhuma imagem de lab precisa de `sshd`: o bastion termina o SSH e faz `docker exec`. Qualquer imagem serve, até `alpine` puro.

## Verificação

```bash
./scripts/verify.sh            # tudo: build, engine, API e bastion
./scripts/verify.sh build      # só compilação e testes
```

São 64 checagens, incluindo isolamento real entre redes, alteração de topologia ao vivo sem recriar container, aluno sem acesso ao lab alheio e SSH caindo dentro do container certo.

`make check` roda gofmt, `go vet` e os testes; é o que deve passar antes de qualquer commit. `make help` lista o resto.

## O que a plataforma faz

- **Catálogo de labs declarativos** — cada cenário é um YAML versionável descrevendo nós, redes, isolamento e limites de recurso.
- **Multi-instância por aluno** — o mesmo template sobe N vezes, com sub-redes próprias e sem colisão de porta.
- **Topologia interativa** — o grafo de containers e redes é o principal instrumento didático; arrastar um nó para uma rede conecta de verdade, ao vivo.
- **Acesso duplo** — terminal no navegador e SSH via bastion, ambos pelo mesmo caminho de autorização.
- **Rede mutável em aula** — conectar e desconectar redes, adicionar e remover portas expostas sem derrubar o ambiente.

## Stack

| Camada | Escolha |
|---|---|
| Backend | Go, SDK oficial `docker/docker/client`, binário único |
| Frontend | Vite + React + TypeScript, TanStack Router/Query, shadcn/ui |
| Proxy e TLS | Traefik, wildcard via ACME DNS-01 na Cloudflare |
| SSH | Bastion próprio em Go (`charmbracelet/wish`), porta 2222 |
| Persistência | SQLite (`modernc.org/sqlite`, Go puro, sem cgo) |
| Hospedagem | VPS dedicado |

## Documentação

| Arquivo | Conteúdo |
|---|---|
| [`docs/PLANO.md`](docs/PLANO.md) | Plano de arquitetura completo: componentes, spec de template, fases 0–11, hardening e critérios de verificação |
| [`docs/DECISOES.md`](docs/DECISOES.md) | Por que cada decisão foi tomada e quais alternativas foram descartadas |
| [`docs/plano.html`](docs/plano.html) | Versão visual do plano — abrir direto no navegador |

## Roadmap

Fases **0–6** compõem a v1 entregável: fundação, engine de labs, API e identidade, painel, acesso, exposição de serviços e produção no VPS.

Fases **7–11** são incrementos que não exigem retrabalho — observabilidade de rede com captura de pacotes, snapshots por ponto, realismo de rede com shaping, modo CTF com scoreboard e transferência de arquivos.

Detalhamento em [`docs/PLANO.md`](docs/PLANO.md).

## Aviso

Os labs rodam containers **propositalmente vulneráveis**. As redes de lab nascem isoladas por declaração no template, e o hardening do host (regras na cadeia `DOCKER-USER`, limites de recurso, capabilities mínimas) é parte obrigatória da fase 6 — não um extra opcional.

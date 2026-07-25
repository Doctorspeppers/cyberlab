# CyberLab

Plataforma para provisionar ambientes de laboratório de cibersegurança sobre Docker, usada para dar aulas práticas a uma turma.

O instrutor escolhe um template do catálogo e cada aluno recebe, em segundos, um ambiente isolado e idêntico — com topologia de rede visível, terminal no navegador e acesso SSH pronto para copiar.

## Estado atual

**v1 completa.** Fases 0 a 6: engine de labs, identidade, painel com topologia interativa, terminal no navegador, bastion SSH, exposição de serviços e deploy de produção.

As fases 7 a 11 — captura de tráfego, snapshots, shaping de rede, modo CTF e SFTP — estão em [`docs/PLANO.md`](docs/PLANO.md).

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

## Publicar serviços do lab

Três modos, escolhidos por porta:

| Modo | Quando usar |
|---|---|
| **proxy** (padrão) | Instantâneo e não derruba o container. O alvo vê o tráfego com o IP do proxy. |
| **binding nativo** | Quando o exercício é sobre a rede: o alvo vê o IP de origem real. Recria o container. |
| **HTTP com TLS** | Aplicações web: subdomínio próprio via Traefik, sem consumir porta do host. |

Uma limitação do Docker que vale conhecer: **porta não é publicável a partir de rede `internal`** — não existe caminho de DNAT. Por isso toda exposição passa por uma rede de borda criada por lab. No modo proxy só o sidecar recebe essa perna; o alvo mantém o isolamento que o template declarou.

## Deploy

Veja [`deploy/DEPLOY.md`](deploy/DEPLOY.md). Resumo: um registro A wildcard na Cloudflare, um token com escopo `Zone:DNS:Edit`, e `docker compose --env-file .env -f deploy/docker-compose.prod.yml up -d --build`.

Quando algo não funcionar, [`deploy/TROUBLESHOOTING.md`](deploy/TROUBLESHOOTING.md) reúne os problemas encontrados em deploy real e o comando que confirma cada diagnóstico — a começar pelo que mais engana: o serviço responder dentro do servidor e sumir para o mundo.

Antes de considerar seguro, leia a seção de firewall: **a publicação de porta do Docker usa DNAT e é avaliada antes do ufw**, então regras para tráfego de container precisam ir na cadeia `DOCKER-USER`. Há um script pronto em `deploy/firewall/`.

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

São 95 checagens contra Docker de verdade — nada é simulado. Entre elas: isolamento real entre redes, alteração de topologia ao vivo sem recriar container, dois alunos com o mesmo cenário sem se enxergarem, aluno sem acesso ao lab alheio, SSH caindo no container certo numa imagem sem sshd, e os três modos de exposição.

Cada etapa roda isolada: `build`, `e2e`, `api`, `ssh`, `expose`, `prod`.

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

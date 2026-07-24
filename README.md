# CyberLab

Plataforma para provisionar ambientes de laboratório de cibersegurança sobre Docker, usada para dar aulas práticas a uma turma.

O instrutor escolhe um template do catálogo e cada aluno recebe, em segundos, um ambiente isolado e idêntico — com topologia de rede visível, terminal no navegador e acesso SSH pronto para copiar.

## Estado atual

**Fase 0 concluída** — fundação de pé: módulo Go, configuração por ambiente, SQLite com migrations embutidas, cliente Docker e healthcheck, empacotados em imagem e compose de desenvolvimento.

Próxima: **fase 1**, a engine de labs (parser de template, provisioner, reconciler).

## Como rodar

Requer Go 1.26+ e Docker com o usuário no grupo `docker`.

```bash
cp .env.example .env          # ajuste DOCKER_GID se necessário
make run                      # sobe direto, sem container
curl -s localhost:8080/healthz
```

Ou pelo compose, que é como roda em produção:

```bash
export DOCKER_GID=$(getent group docker | cut -d: -f3)
docker compose up -d --build
docker compose logs -f
```

O `/healthz` confirma as duas dependências duras — banco e daemon Docker — e devolve `503` se qualquer uma falhar:

```json
{"status":"ok","version":"dev","checks":{"database":"ok","docker":"ok"},"docker_version":"29.1.3"}
```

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

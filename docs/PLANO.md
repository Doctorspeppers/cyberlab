# CyberLab — Plataforma de Labs de Cibersegurança sobre Docker

## Context

Você dá aulas de cibersegurança para um grupo e precisa provisionar cenários práticos (atacante, alvos vulneráveis, segmentação de rede, pivoting) sem montar tudo à mão a cada aula. A ideia inicial era uma ferramenta local ligada ao socket Docker; nas definições ela cresceu para uma **plataforma multi-tenant hospedada num VPS**, onde:

- cada aluno tem conta, sobe suas próprias instâncias de labs a partir de um catálogo e as destrói;
- cada nó do lab é acessível por **SSH** e por **terminal no navegador**;
- a **topologia de rede é visual** — é o principal instrumento didático;
- serviços web dos labs ganham subdomínio próprio com TLS via **Traefik + Cloudflare**;
- portas e conexões de rede podem ser adicionadas/removidas ao vivo, durante a aula.

O resultado esperado é: você abre o painel, escolhe um template, e 30 segundos depois cada aluno tem um ambiente isolado e idêntico, com credenciais de acesso prontas.

---

## Decisões travadas

| Tema | Decisão |
|---|---|
| Backend | Go (SDK oficial `docker/docker/client`), binário único |
| Frontend | Vite + React + TypeScript, TanStack Router/Query, shadcn/ui |
| Roteamento HTTP | Traefik, certificado wildcard via ACME **DNS-01** na Cloudflare |
| DNS | Um registro A wildcard `*.labs.dominio.com` criado uma vez; subir lab não toca em DNS |
| SSH | Bastion próprio em Go na **porta 2222**; painel mostra o comando pronto e um bloco `~/.ssh/config` |
| Login | Contas locais com convite por link; chave pública SSH no perfil |
| Permissão do aluno | Sobe/destrói labs do catálogo, sujeito a quota; controle total dentro do próprio lab |
| Portas dinâmicas | Híbrido: sidecar socat (padrão, instantâneo) + recriar container (binding nativo) |
| Postura de rede | Declarada por template |
| Hospedagem | VPS remoto dedicado; esta máquina é só desenvolvimento |

---

## Restrições técnicas que moldam o desenho

Três limitações reais do Docker/Traefik definem boa parte da arquitetura. Elas não são contornáveis, são para se projetar em cima:

1. **`POST /containers/{id}/update` não altera `PortBindings`.** A Engine API só muda limites de recurso e restart policy. Publicar uma porta nova num container rodando exige recriá-lo **ou** um proxy externo. Daí o modo híbrido.
2. **Traefik não roteia SSH por hostname.** Roteamento TCP depende de `HostSNI`, que exige TLS na conexão — SSH puro não tem SNI. Daí o bastion próprio, que resolve o destino pelo *username* em vez do hostname.
3. **`docker network connect/disconnect` funciona em container rodando.** Este é o único dos três que joga a favor: conectar e desconectar redes ao vivo é nativo, instantâneo e é exatamente o gesto didático mais valioso (segmentação, pivoting, isolamento de um host comprometido).

---

## Arquitetura

Dois planos separados, com fronteira de confiança entre eles.

**Control plane** (`docker-compose`, containers de infraestrutura):

| Serviço | Papel |
|---|---|
| `traefik` | TLS wildcard, roteia `*.labs.dominio.com` para serviços web dos labs e para o painel |
| `cyberlabd` | Cérebro em Go: REST + WebSocket, orquestra Docker, serve o frontend embutido |
| `cyberlab-ssh` | Bastion SSH em Go, porta 2222 |
| `postgres` | Usuários, convites, labs, quotas — em volume nomeado |

**Lab plane**: containers e redes criados dinamicamente, todos etiquetados e prefixados.

Regra de ouro de segurança: **apenas `cyberlabd` monta `/var/run/docker.sock`**. O socket Docker equivale a root no host. Traefik **não** recebe o socket — em vez do Docker provider, `cyberlabd` escreve configuração dinâmica em arquivo e o Traefik faz watch. Isso elimina a superfície de ataque mais óbvia e ainda dá controle total e auditável das regras de roteamento.

### Labels como fonte da verdade

O estado real vive no Docker, não no banco. Todo objeto criado recebe:

```
cyberlab.managed=true
cyberlab.lab.id=<uuid>
cyberlab.lab.slug=<slug curto>
cyberlab.owner.id=<user uuid>
cyberlab.template=<nome>
cyberlab.node=<nome do nó>
cyberlab.role=node|sidecar|egress
```

Consequência: `cyberlabd` se recupera sozinho após restart, e uma limpeza de emergência é um `docker rm -f $(docker ps -aq -f label=cyberlab.managed=true)`. O Postgres guarda o que não cabe em label (usuários, quotas, sessões, histórico).

Nomes prefixados evitam colisão com seus outros projetos no host: containers `cl-<slug>-<nó>`, redes `cl-<slug>-<rede>`.

### Reconciler + eventos

Uma goroutine assina o stream `client.Events()` do Docker e empurra mudanças para o painel via WebSocket — a topologia é viva, sem polling. Em paralelo, um loop de reconciliação a cada 30s compara Docker × Postgres e corrige divergências (container morto, rede órfã).

Um **reaper** destrói labs após TTL de inatividade — obrigatório num VPS, senão a máquina enche em duas semanas.

---

## Spec de template

O catálogo é um diretório de YAML versionáveis. Exemplo (`templates/pivoting-basico.yml`):

```yaml
name: pivoting-basico
description: DMZ + rede interna; comprometer o web server e pivotar para o banco
version: 1

networks:
  - name: dmz
    subnet: 10.10.1.0/24
    internal: true          # sem saída para internet nem para a LAN do VPS
  - name: interna
    subnet: 10.10.2.0/24
    internal: true

nodes:
  - name: kali
    image: kalilinux/kali-rolling
    networks: [dmz]
    capabilities: [NET_ADMIN, NET_RAW]
    egress: true            # ganha rede extra com saída, para apt/pip
    shell: /bin/bash

  - name: web
    image: vulnerables/web-dvwa
    networks: [dmz, interna]
    expose_http:
      - port: 80
        subdomain: dvwa     # vira dvwa-<slug>.labs.dominio.com

  - name: db
    image: mysql:5.7
    networks: [interna]
    env:
      MYSQL_ROOT_PASSWORD: senha-fraca

limits:
  cpus: "0.5"
  memory: 512m

ttl_hours: 8
```

`internal: true` por rede é o mecanismo de isolamento; `egress: true` por nó anexa uma rede `cl-<slug>-egress` (bridge normal, com NAT) só àquele nó. Como a rede de egress é **por lab**, não há caminho lateral entre labs de alunos diferentes.

---

## Exposição de serviços — três modos

O painel oferece os três; qual usar é escolha por porta.

**HTTP (caminho principal).** `cyberlabd` escreve o router no arquivo dinâmico do Traefik e conecta o Traefik à rede de borda daquele lab. Nenhuma porta de host é consumida, TLS sai de graça do wildcard, e o endereço é legível: `dvwa-a1b2c3.labs.dominio.com`. Como o Traefik entra numa rede **por lab** (e não numa rede compartilhada), o isolamento entre labs continua de pé.

**TCP arbitrária via sidecar (padrão para não-HTTP).** Sobe um container `alpine/socat` na mesma rede do alvo, publicando uma porta de host de uma faixa gerenciada (ex. 30000–32000) e encaminhando para `<nó>:<porta>`. Instantâneo, não derruba o alvo, e remover a exposição é só matar o sidecar. Ressalva didática a comunicar em aula: o alvo vê o tráfego com o IP do proxy, então exercícios de análise de origem devem usar o outro modo.

**Recriar container.** Remove e recria com o novo `PortBindings`, preservando volumes, labels e conexões de rede. Entrega binding nativo real, ao custo de perder estado em memória e processos rodando. É a opção certa quando o exercício é sobre a própria rede.

Conectar/desconectar rede é caso à parte: nativo, ao vivo, sem sidecar e sem recriação.

---

## Acesso aos containers

Web terminal e bastion SSH compartilham **um único caminho de código** (`internal/execstream`), o que garante que a checagem de autorização é a mesma nos dois. Ambos usam `ContainerExecAttach` do SDK.

Ganho importante: **nenhuma imagem de lab precisa de `sshd` instalado**. O bastion não fala SSH com o container — ele termina o SSH do aluno e faz `docker exec`. Qualquer imagem funciona, até `alpine` puro.

**Bastion** (`github.com/charmbracelet/wish`, sobre `gliderlabs/ssh`):

- Autentica por chave pública cadastrada no perfil, com fallback para senha da conta.
- Destino codificado no **username**: `ssh -p 2222 a1b2c3-kali@labs.dominio.com` cai direto no nó `kali` do lab `a1b2c3`, após checagem de propriedade.
- Username simples (`ssh -p 2222 pedro@labs.dominio.com`) abre um menu interativo em bubbletea listando os labs e nós do aluno.
- Grava as sessões em formato asciinema — material de revisão pós-aula.

O painel exibe, por nó, o comando pronto para copiar **e** o bloco `~/.ssh/config` já preenchido com o usuário do aluno:

```
Host lab-*
  HostName labs.dominio.com
  Port 2222
  User %n
```

Assim quem quiser digita `ssh lab-a1b2c3-kali` e esquece a porta.

O bastion escuta em **2222 dentro do container**, publicado como `2222:2222` — sem root e sem `CAP_NET_BIND_SERVICE`. O `sshd` do host fica intocado na 22, risco de lockout zero. Migrar para a 22 depois é só mudar a publicação (no Ubuntu 24.04 exige mexer no `ssh.socket`, não no `sshd_config` — o SSH é ativado por socket e a diretiva `Port` é ignorada).

Registro DNS do bastion precisa ser **cinza (DNS only)** na Cloudflare — o proxy laranja só passa HTTP/HTTPS; SSH exigiria Spectrum, que é pago.

---

## Estrutura de diretórios

```
cyber/
├── cmd/
│   ├── cyberlabd/           # API + frontend embutido (embed.FS)
│   └── cyberlab-ssh/        # bastion
├── internal/
│   ├── dockerx/             # wrapper do SDK: containers, redes, exec, eventos
│   ├── lab/                 # template parser, provisioner, reconciler, reaper
│   ├── expose/              # sidecar socat, recreate, gerador de config do Traefik
│   ├── execstream/          # exec compartilhado entre web terminal e bastion
│   ├── auth/                # contas, convites, sessões, chaves SSH, RBAC, quotas
│   ├── store/               # postgres (jackc/pgx) + migrations embutidas
│   └── api/                 # handlers REST + WebSocket
├── templates/               # catálogo YAML
├── web/                     # Vite + React
│   └── src/{routes,components,lib}
└── deploy/
    ├── docker-compose.prod.yml
    ├── traefik/traefik.yml
    └── firewall/docker-user.rules
```

**Dependências Go**: `docker/docker/client`, `charmbracelet/wish` + `bubbletea`, `go-chi/chi/v5`, `coder/websocket`, `jackc/pgx/v5` (driver puro em Go — binário estático, sem cgo), `golang.org/x/crypto` (argon2id), `gopkg.in/yaml.v3`.

**Frontend**: `@xyflow/react` para a topologia (suporta arrastar nó para dentro de uma rede, que dispara `network connect`), `@xterm/xterm` + `addon-fit` para o terminal.

---

## Repositório (primeiro passo)

Repositório **privado** `Doctorspeppers/cyberlab`, criado a partir de `/home/pedrosantos/Projetos/cyber`. Verificado: `gh` 2.45.0 autenticado como `Doctorspeppers` (conta de usuário, não organização), token com escopo `repo`, e o nome está livre.

Ressalva de ambiente: `git config user.name` e `user.email` **não estão definidos** nesta máquina. Precisam ser configurados no escopo do repositório antes do primeiro commit, senão ele falha.

Conteúdo inicial — documentação apenas; a implementação começa na fase 0:

| Arquivo | Conteúdo |
|---|---|
| `README.md` | O que é, para quem, como vai rodar, e o estado atual (planejamento) |
| `docs/PLANO.md` | Este plano de arquitetura na íntegra |
| `docs/DECISOES.md` | Registro das decisões com o porquê, incluindo as alternativas descartadas |
| `docs/plano.html` | Versão visual do plano, local, aberta no navegador — sem publicação externa |
| `.gitignore` | Go + Node + artefatos locais (`.env`, `*.db`, `acme.json`, `dist/`, `node_modules/`) |
| `templates/.gitkeep` | Reserva o diretório do catálogo |

O `DECISOES.md` registra o caminho percorrido, não só o resultado — o valor está em não reabrir discussões já fechadas:

- **SSH via bastion próprio**, e não porta por container, TCP+TLS no Traefik ou Cloudflare Tunnel. Descartadas por, respectivamente: exigir `sshd` em toda imagem com porta mudando a cada recriação; obrigar o aluno a usar stunnel no cliente; e amarrar o lab à conta Cloudflare com instalação extra por aluno.
- **Bastion na 2222**, e não tomar a 22 do host. Risco de lockout zero; o custo é o aluno ver a flag `-p 2222`, que o bloco `~/.ssh/config` esconde.
- **Wildcard + DNS-01**, e não registro por lab via API. Evita latência de propagação na criação de lab, limpeza de registros órfãos e token com escopo de escrita amplo.
- **Traefik sem o socket Docker**, usando file provider. Menos superfície de ataque e regras auditáveis.
- **Traefik entra numa rede por lab**, e não numa rede de borda compartilhada — esta última criaria caminho lateral entre labs de alunos diferentes.
- **Rede de egress por lab**, pelo mesmo motivo.
- **Nada é publicado externamente.** O plano fica no repositório privado e em arquivo local.

## Fases de implementação

**Fase 0 — fundação.** `go.mod`, esqueleto de diretórios, `docker-compose.yml` de desenvolvimento, PostgreSQL com migrations embutidas, healthcheck. Instalar Go e Node nesta máquina (nenhum dos dois está presente hoje; só há Python 3.12 e Docker 29.1.3).

**Fase 1 — engine de labs.** Parser do YAML, provisioner (cria redes → containers → conecta → inicia), destruição idempotente, esquema de labels, reconciler e stream de eventos do Docker. Testável só por CLI, antes de existir UI.

**Fase 2 — API e identidade.** Contas, convites por link, sessões, chaves SSH, RBAC (instrutor/aluno), quotas (labs ativos, CPU, memória, TTL). REST + WebSocket de eventos.

**Fase 3 — painel.** Vite + TanStack + shadcn. Catálogo, meus labs, ações de ciclo de vida, e a **topologia interativa** em React Flow — o item de maior valor didático, merece o maior cuidado de UX.

**Fase 4 — acesso.** `execstream`, terminal web e bastion SSH (nessa ordem: o terminal valida o exec, o bastion reusa). Gravação de sessão.

**Fase 5 — exposição.** Os três modos, mais a integração Traefik (file provider) e o ACME DNS-01 com token Cloudflare. É aqui que os subdomínios por lab passam a funcionar.

**Fase 6 — produção no VPS.** Compose de produção, wildcard A record, hardening.

---

## Hardening do VPS (fase 6)

O ponto sensível: você vai rodar containers **propositalmente vulneráveis** numa máquina com IP público.

- Publicação de porta do Docker usa DNAT e **passa por cima do ufw**. Regras de firewall para tráfego de lab precisam ir na cadeia `DOCKER-USER`, não no ufw. Um `ufw deny` dá falsa sensação de segurança aqui.
- Regras em `DOCKER-USER` bloqueando tráfego das sub-redes de lab para faixas RFC1918 e para o IP do próprio host, exceto o necessário. Sem isso, um container comprometido enxerga os serviços internos do VPS.
- `no-new-privileges`, limites de CPU/memória e PIDs em todo container de lab; `NET_ADMIN`/`NET_RAW` só nos nós que o template declara.
- Rate limiting e fail2ban no bastion.
- Backup do volume do Postgres + do `acme.json` do Traefik.
- Token Cloudflare com escopo mínimo: apenas `Zone:DNS:Edit` na zona usada.

---

## Verificação

Ponta a ponta, na ordem em que as fases entregam:

1. **Engine (fase 1):** subir `pivoting-basico` por CLI; `docker ps --filter label=cyberlab.managed=true` mostra os 3 nós; `docker network inspect cl-<slug>-interna` mostra `web` e `db` e não mostra `kali`. Destruir e confirmar que nenhum container/rede órfão sobra.
2. **Isolamento:** de dentro do `db`, `ping 8.8.8.8` deve falhar; de dentro do `kali` (que tem `egress: true`), deve funcionar. De dentro de qualquer nó, alcançar um serviço do VPS deve falhar.
3. **Topologia (fase 3):** arrastar `kali` para a rede `interna` no painel; confirmar por `docker network inspect` que a conexão existe e que `kali` passa a pingar `db`. Desconectar e confirmar que o ping para.
4. **Acesso (fase 4):** abrir terminal web no `kali`; em paralelo, `ssh -p 2222 <slug>-kali@labs.dominio.com` da sua máquina e confirmar que cai no mesmo container. Tentar acessar o lab de outro aluno pelo bastion e confirmar a recusa.
5. **Exposição (fase 5):** expor a 80 do `web` como HTTP → `curl -I https://dvwa-<slug>.labs.dominio.com` retorna 200 com certificado válido. Expor uma porta TCP via sidecar e conferir que o container do alvo **não** reiniciou (`docker inspect -f '{{.State.StartedAt}}'` inalterado antes/depois). Repetir no modo recriar e confirmar que o binding aparece em `docker port`.
6. **Multi-instância:** subir o mesmo template para dois alunos; confirmar sub-redes distintas, ausência de colisão de porta de host, e que um lab não alcança o outro.
7. **Resiliência:** `docker restart cyberlabd` com labs no ar; o painel deve reconstruir o estado inteiro a partir das labels, sem derrubar nada.

---

## Próximas fases (pós-v1)

Nada aqui exige retrabalho no que foi construído: o spec de template e o esquema de labels já comportam todos estes itens. A ordem é por valor didático.

**Fase 7 — Observabilidade de rede.** Sidecar `tcpdump` anexável a qualquer rede do lab pelo painel, gravando pcap em volume. Download direto e um visualizador de fluxo (quem falou com quem, em que porta) sobre o mesmo dado. Transforma o lab em material de análise de tráfego, que hoje exige Wireshark na máquina do aluno.

**Fase 8 — Snapshots e reset por ponto.** `docker commit` de um nó vira uma imagem marcada com label do lab; o aluno restaura o nó a um ponto anterior sem destruir o lab inteiro. Habilita exercícios de "compare o antes e o depois" e encurta muito a recuperação quando alguém quebra o ambiente no meio da aula.

**Fase 9 — Realismo de rede.** Shaping com `tc` por interface (latência, perda, banda) declarado no template, e suporte a `macvlan` para nós que precisam de IP na LAN real. Aproxima os labs de cenários de campo em vez de rede de laboratório perfeita.

**Fase 10 — Modo CTF.** Flags plantadas por nó na provisão, submissão pelo painel, scoreboard por turma e cronômetro. É a fase de maior efeito sobre engajamento; depende de identidade e quotas, que a v1 já entrega.

**Fase 11 — Transferência de arquivos.** Subsistema SFTP no bastion e upload/download pelo painel, reusando a mesma checagem de autorização do `execstream`. Resolve a distribuição de binários, wordlists e artefatos de análise sem passar por serviço externo.

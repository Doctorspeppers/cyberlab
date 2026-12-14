# CyberLab

**Laboratórios de cibersegurança sob demanda, direto no Docker.**

O CyberLab provisiona ambientes práticos de aula a partir de cenários
declarativos em YAML. O instrutor escolhe um cenário do catálogo e cada
aluno recebe, em segundos, uma cópia isolada e idêntica do ambiente: hosts,
redes segmentadas, topologia visível e interativa no navegador, terminal web
e acesso SSH pronto para copiar.

Sem máquinas virtuais pesadas, sem cada aluno montando o próprio ambiente e
sem um aluno enxergando o lab do outro.

## Para quem é

- **Instrutores** que dão aulas práticas de redes, segurança ofensiva,
  segmentação, pivoting, OWASP e temas vizinhos, e querem o cenário de pé
  antes de a turma terminar de sentar.
- **Turmas e comunidades** que precisam de ambientes descartáveis e
  reprodutíveis para exercícios e CTFs internos.
- **Quem estuda por conta própria** e quer subir um cenário de ataque e
  defesa numa máquina só, com isolamento de verdade entre as redes.

## Como funciona

1. Um cenário é um arquivo YAML versionável que descreve nós (containers),
   redes, isolamento, limites de recurso e tempo de vida do lab.
2. Ao criar um lab, a plataforma provisiona os containers e as redes daquele
   aluno, com sub-redes próprias e sem colisão de porta com os demais.
3. O aluno acessa cada host pelo terminal no navegador ou por SSH, explora a
   topologia ao vivo e pode conectar e desconectar redes durante o exercício.
4. No fim do prazo (TTL do cenário) ou quando o aluno destrói o lab,
   containers e redes são removidos automaticamente.

## Funcionalidades

- **Catálogo de cenários declarativos** em YAML, com roteiro de aula opcional
  visível apenas para instrutores. O roteiro é um arquivo privado do
  instrutor, fora do repositório: cenário público não entrega as respostas.
- **Editor de cenários no painel**, com validação, versões, publicação,
  arquivamento e lab de teste antes de liberar para a turma.
- **Multi-instância por aluno**: o mesmo cenário sobe N vezes, isolado por
  aluno, inclusive com rede compartilhada opcional para aulas em que a turma
  precisa se enxergar.
- **Topologia interativa ao vivo**: o grafo de containers e redes é o
  instrumento didático. Arrastar um nó para uma rede conecta de verdade, sem
  recriar o container.
- **Terminal no navegador** em cada host, com **terminal cooperativo**:
  compartilhe a sessão por código ou link e acompanhe o aluno trabalhando,
  com passagem de controle (driver) quando fizer sentido.
- **Bastion SSH próprio**: o destino vai no nome de usuário e nenhuma imagem
  de lab precisa de `sshd`. Qualquer imagem serve, até `alpine` puro.
- **Captura de tráfego** por nó, com lista de fluxos, inspeção de pacotes e
  download do arquivo de captura.
- **Exposição de serviços** em três modos, escolhidos por porta: proxy
  instantâneo, binding nativo (o alvo vê o IP de origem real) e HTTP com TLS
  em subdomínio próprio via Traefik.
- **Contas com papéis** de instrutor e aluno, convites, quota de labs por
  usuário e chaves SSH cadastráveis pelo painel.
- **Limpeza automática**: labs expirados e redes órfãs são recolhidos pela
  plataforma, e o `/healthz` confirma banco e daemon Docker.

## Cenários inclusos

| Cenário | O que exercita |
|---|---|
| `redes-basico` | Três hosts em duas redes: segmentação e o que uma ponte entre redes significa. Leve, só Alpine. |
| `aula-portas` | A turma inteira na mesma rede, descobrindo colegas e conversando por portas TCP. |
| `aula-segmentacao` | Duas redes e um host com um pé em cada: descobrir a fronteira, prová-la e derrubá-la. |
| `pivoting-basico` | DMZ e rede interna: comprometer o servidor web e pivotar até o banco de dados. |
| `web-owasp` | Juice Shop e DVWA lado a lado, com estação de trabalho, para exercícios do OWASP Top 10. |
| `web-ctf` | Juice Shop e CTFd compartilhados: a turma inteira competindo pelas mesmas flags, com placar ao vivo. |
| `atacante` | Estação Kali avulsa, com internet, para atacar alvos expostos por outros labs. |
| `dev-ubuntu` | Estação de desenvolvimento Ubuntu (Node, Python e Go) com Postgres ao lado, para aulas de programação acompanhadas pelo terminal compartilhado. |

Os cenários que usam imagens próprias do projeto (`atacante`, `dev` e
`aula-portas`) apontam para o registry da instância de referência. Para rodar
na sua máquina, construa as imagens localmente com os Dockerfiles em
[`deploy/images/`](deploy/images/) e ajuste o prefixo das imagens nos
templates, ou aponte para o seu próprio registry. O `redes-basico` usa só
imagens públicas e sobe em qualquer instalação.

## Começando rápido

Requer Docker com o plugin compose e o usuário no grupo `docker`.

```bash
git clone https://github.com/Doctorspeppers/cyberlab.git
cd cyberlab
export DOCKER_GID=$(getent group docker | cut -d: -f3)
docker compose up -d --build
```

Isso sobe o painel, o PostgreSQL e o MinIO, escutando só no loopback
(`http://127.0.0.1:8080`). Crie a primeira conta de instrutor:

```bash
docker compose exec cyberlabd cyberlab user add voce@exemplo.com -papel instructor
docker compose exec cyberlabd cyberlab passwd voce@exemplo.com
```

Abra o painel, entre com essa conta e crie o primeiro lab a partir do
catálogo. O cenário `redes-basico` é o caminho mais curto para ver a
plataforma funcionando de ponta a ponta.

Para confirmar que está tudo de pé:

```bash
curl http://127.0.0.1:8080/healthz
```

## Rodando a partir do código

Requer Go 1.26+, Node 20+ e Docker com o usuário no grupo `docker`. O banco
pode ser o PostgreSQL do compose de desenvolvimento.

```bash
cp .env.example .env
docker compose up -d postgres minio
make all                       # compila o painel e os binários
./bin/cyberlab user add voce@exemplo.com -papel instructor
./bin/cyberlab passwd voce@exemplo.com
./bin/cyberlabd                # painel em http://127.0.0.1:8080
```

Em outro terminal, para o acesso SSH:

```bash
go run ./cmd/cyberlab-ssh      # bastion em 0.0.0.0:2222
```

## Acesso aos containers

Duas portas de entrada, um caminho de código só, o que garante que a
checagem de autorização é a mesma nos dois:

- **Terminal no navegador**, pelo botão em cada host na página do lab.
- **SSH pelo bastion**, com o destino no nome de usuário:

```bash
ssh -p 2222 a1b2c3-kali@labs.exemplo.com    # direto no nó
ssh -p 2222 voce@labs.exemplo.com           # menu com seus labs
```

O bastion termina o SSH e faz `docker exec` no container certo, depois de
confirmar que o lab pertence a quem está conectando. É por isso que nenhuma
imagem de lab precisa rodar `sshd`.

## Publicar serviços do lab

Três modos, escolhidos por porta:

| Modo | Quando usar |
|---|---|
| **proxy** (padrão) | Instantâneo e não derruba o container. O alvo vê o tráfego com o IP do proxy. |
| **binding nativo** | Quando o exercício é sobre a rede: o alvo vê o IP de origem real. Recria o container. |
| **HTTP com TLS** | Aplicações web: subdomínio próprio via Traefik, sem consumir porta do host. |

Uma limitação do Docker que vale conhecer: **porta não é publicável a partir
de rede `internal`**, porque não existe caminho de DNAT. Por isso toda
exposição passa por uma rede de borda criada por lab. No modo proxy só o
sidecar recebe essa perna; o alvo mantém o isolamento que o cenário declarou.

## Criando um cenário

Um cenário mínimo, no mesmo formato dos inclusos em
[`templates/`](templates/):

```yaml
name: meu-cenario
description: Dois hosts que não se enxergam, e uma ponte entre eles
version: 1

networks:
  - name: publica
    subnet: 10.20.1.0/24
    internal: true
  - name: privada
    subnet: 10.20.2.0/24
    internal: true

nodes:
  - name: visitante
    image: alpine:3.22
    networks: [publica]

  - name: app
    image: alpine:3.22
    networks: [publica, privada]

  - name: banco
    image: alpine:3.22
    networks: [privada]

limits:
  cpus: "0.25"
  memory: 128m
  pids: 128

ttl_hours: 4
```

Redes nascem isoladas (`internal: true`) e só alcançam a internet nos nós que
declaram `egress: true`, por uma rede de saída criada por lab. Cenários
também podem ser criados e versionados direto no painel, sem tocar em
arquivo.

## Deploy em produção

O guia completo está em [`deploy/DEPLOY.md`](deploy/DEPLOY.md): um registro A
wildcard no DNS, um token da Cloudflare com escopo `Zone:DNS:Edit` para o
certificado wildcard via ACME DNS-01, e o compose de produção com Traefik,
bastion SSH, PostgreSQL, MinIO e registry próprio.

Quando algo não funcionar, [`deploy/TROUBLESHOOTING.md`](deploy/TROUBLESHOOTING.md)
reúne os problemas encontrados em deploy real e o comando que confirma cada
diagnóstico.

## Segurança

Leia isto antes de expor uma instância:

- Os labs rodam containers **propositalmente vulneráveis**. Isso é o produto,
  e também é o risco.
- O serviço principal monta o socket do Docker, que equivale a root no host.
  Só ele monta o socket; nenhum outro serviço da plataforma tem esse acesso.
- A publicação de porta do Docker usa DNAT e é avaliada **antes** do `ufw`.
  Regras para tráfego de container precisam ir na cadeia `DOCKER-USER`; há um
  script pronto em [`deploy/firewall/`](deploy/firewall/).
- O isolamento entre alunos é por rede e por autorização: cada lab tem redes
  próprias, egress é opt-in por nó, e terminal e SSH passam pela mesma
  checagem de propriedade.
- Limites de CPU, memória e processos são declarados por cenário, e labs têm
  tempo de vida máximo.

Rode em máquina dedicada ou descartável, nunca ao lado de serviços que você
não pode perder.

## Desenvolvimento

```bash
make check                     # gofmt, go vet e testes
make help                      # lista os demais alvos
./scripts/verify.sh            # verificação completa contra Docker de verdade
./scripts/verify.sh build      # só compilação e testes
```

A verificação de ponta a ponta exercita isolamento real entre redes,
alteração de topologia ao vivo sem recriar container, dois alunos no mesmo
cenário sem se enxergarem, recusa de acesso ao lab alheio, SSH caindo no
container certo numa imagem sem `sshd` e os modos de exposição. Nada é
simulado.

## Stack

| Camada | Escolha |
|---|---|
| Backend | Go, SDK oficial do Docker, binários únicos |
| Frontend | Vite, React e TypeScript, TanStack Router/Query, shadcn/ui |
| Proxy e TLS | Traefik, wildcard via ACME DNS-01 na Cloudflare |
| SSH | Bastion próprio em Go (`charmbracelet/wish`), porta 2222 |
| Persistência | PostgreSQL via `pgx`; MinIO para uploads de cenários |
| Orquestração | Docker Engine e Compose, sem Kubernetes |

As decisões de arquitetura e as alternativas descartadas estão registradas em
[`docs/DECISOES.md`](docs/DECISOES.md).

## Licença

[MIT](LICENSE). Use, modifique e redistribua, mantendo o aviso de copyright.

## Autor

Feito por [Pedro Antonio dos Santos (Pepper)](https://pepper.dev.br), para
aulas práticas de cibersegurança e redes.

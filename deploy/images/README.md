# Imagens do CyberLab

| Imagem | Base | Tamanho | Para quê |
|---|---|---|---|
| `cyberlab/atacante:1` | `kalilinux/kali-rolling` | 5,14 GB | Exercícios de ataque |
| `cyberlab/dev:1` | `ubuntu:24.04` | 1,83 GB | Aula de desenvolvimento |
| `cyberlab/aula-portas:1` | `ubuntu:24.04` | 448 MB | Aula sobre portas e conexões TCP |
| `cyberlab/tcpdump:1` | `alpine:3.22` | ~10 MB | Sidecar efêmero de captura de tráfego (fase 7) — nunca provisionado por um template, só criado sob demanda por `internal/capture` |

Construídas com `deploy/images/build.sh`, que builda, tagueia local **e**
para o registry privado (`registry.labs.pepper.dev.br`, fase 13), e dá push.
`EnsureImage` consulta a imagem local antes de tentar baixar, então mesmo sem
`docker login` feito o provisionador encontra a tag local sem prefixo.

## Por que existe uma imagem própria de atacante

A imagem oficial `kalilinux/kali-rolling` tem **186 MB e é uma casca**. Ela traz
os repositórios do Kali configurados e mais nada — nem `curl`, nem `python3`,
nem `nmap`. Confira você mesmo:

```bash
docker run --rm kalilinux/kali-rolling sh -c 'command -v nmap || echo ausente'
```

Instalar as ferramentas dentro do lab funciona: os nós com `egress: true`
alcançam a internet. Mas como padrão é ruim por dois motivos que só aparecem em
sala:

- **Cada aluno baixa tudo de novo.** Dez alunos, dez downloads de centenas de
  megabytes. A aula para esperando o `apt`.
- **O lab deixa de ser reprodutível.** O que está instalado passa a depender do
  dia, da versão do repositório e de a rede ter funcionado naquele momento.

Construir uma vez e reusar troca isso por um download só, no servidor.

## Construir

```bash
docker login registry.labs.pepper.dev.br   # uma vez por máquina
./deploy/images/build.sh atacante 1
```

Builda, tagueia `cyberlab/atacante:1` (local) e
`registry.labs.pepper.dev.br/cyberlab/atacante:1` (registry), e dá push da
segunda. O provisionador usa a imagem local quando ela existe — `EnsureImage`
consulta antes de baixar —, então mesmo sem `docker login` o build local
sozinho já funciona; o push só importa pra outra máquina puxar a mesma
imagem sem rebuildar.

Para uma imagem enxuta, sem o Metasploit, que sozinho passa de 2 GB:

```bash
./deploy/images/build.sh atacante 1-enxuta --build-arg COM_METASPLOIT=false
```

## O que vem dentro

| Categoria | Ferramentas |
|---|---|
| Sistema | `curl`, `wget`, `git`, `vim`, `nano`, `jq`, `tmux`, `python3`, `pip` |
| Rede | `iproute2`, `ping`, `traceroute`, `dig`, `whois`, `netcat`, `arping` |
| Reconhecimento | `nmap`, `masscan` |
| Tráfego | `tcpdump`, `tshark` |
| Web | `sqlmap`, `nikto`, `gobuster`, `wfuzz`, `whatweb`, `dirb` |
| Senhas | `hydra`, `john`, `hashcat`, `wordlists` (com o `rockyou` já descompactado) |
| Serviços | `smbclient`, `ldap-utils`, `ftp`, `telnet`, `snmp` |
| Exploração | `metasploit-framework` (opcional) |

O `rockyou.txt` vem descompactado de propósito: descobrir que ele está em `.gz`
no meio do exercício é atrito sem valor didático.

## Estender

Para acrescentar ferramenta, edite o `Dockerfile`, suba a tag e aponte os
templates:

```bash
./deploy/images/build.sh atacante 2
sed -i 's|cyberlab/atacante:1|registry.labs.pepper.dev.br/cyberlab/atacante:2|' templates/*.yml
```

Marcar versão em vez de reusar `:1` evita o pior dos casos: um aluno com a
imagem antiga em cache e outro com a nova, no mesmo exercício, com resultados
diferentes.

## A estação de desenvolvimento

`cyberlab/dev:1` existe para o outro tipo de aula: acompanhar o aluno
programando, não atacando. A de ataque não serve para isso — é Kali com
wordlists e Metasploit e **nenhum runtime**.

```bash
./deploy/images/build.sh dev 1
```

| Categoria | O que vem |
|---|---|
| Runtimes | Node 24 (`npm`, `pnpm`), Python 3.12 (`pip`, `venv`), Go 1.26 |
| Compilar | `build-essential` (gcc 13), `make`, `cmake`, `pkg-config` |
| Editores | `vim`, `nano` |
| Trabalho | `git`, `git-lfs`, `tmux`, `jq`, `rg`, `fd`, `bat`, `tree`, `htop`, `zip` |
| Bancos | `psql`, `mysql`, `redis-cli`, `sqlite3` |
| Rede | `curl`, `wget`, `ping`, `dig`, `netcat`, `ssh` |

Três decisões que valem explicação:

**Roda como root, e não tem `sudo`.** O provisionador cria os containers com
`no-new-privileges`, que desliga setuid — `sudo` instalado simplesmente não
funcionaria. Ficar sem poder instalar pacote trava o aluno no primeiro
`pip install`, então o padrão é root. O container é descartável e a rede do lab
é isolada; um `sudo` presente e quebrado seria pior que a ausência dele.

**`PIP_BREAK_SYSTEM_PACKAGES=1`.** O Ubuntu 24.04 segue a PEP 668 e recusa
`pip install` fora de venv. Correto num servidor, atrito puro num container que
morre no fim da aula.

**Node e Go não vêm do `apt`.** As versões do Ubuntu atrasam o bastante para o
aluno bater em recurso de linguagem que o runtime não tem. Node vem do
repositório oficial da NodeSource, Go do tarball do go.dev.

O cenário `templates/dev-ubuntu.yml` junta essa estação a um Postgres numa rede
isolada. A estação tem `egress: true` — sem internet, `npm install` não roda; o
banco não tem, porque não precisa. O `DATABASE_URL` já vem no ambiente, então
`psql` sem argumento nenhum cai no banco certo.

Para ver a aplicação no navegador, publique a porta pelo painel **depois** de
subir o servidor de desenvolvimento. O template não publica nada de antemão de
propósito: porta publicada sem ninguém escutando atrás responde erro, e o aluno
passaria a aula achando que a plataforma está quebrada.

## A aula de portas

`cyberlab/aula-portas:1` é a única imagem cujo conteúdo principal **não mora
neste repositório**: os três scripts da aula (`descobrir`, `escutar`,
`conectar`) vêm de [github.com/Doctorspeppers/aula-portas](https://github.com/Doctorspeppers/aula-portas),
clonado no build.

A separação é proposital. O aluno consegue ler o fonte do que está rodando —
em `/opt/aula/bin` dentro do container, ou no navegador —, e o material da aula
pode ser corrigido sem tocar na plataforma.

```bash
./deploy/images/build.sh aula-portas 1 --build-arg AULA_REF=v4
```

`AULA_REF` é uma **tag**, nunca `main`. Duas razões: o Docker cacheia a camada
do `git clone` e não perceberia mudança em `main`, e imagem que muda sozinha
entre duas turmas é o tipo de problema que só aparece em sala. Script novo ⇒
tag nova ⇒ rebuild apontando para ela.

O cenário `templates/aula-portas.yml` usa a **rede compartilhada** — ver a
seção abaixo, porque é a única exceção ao isolamento por aluno da plataforma.

## Redes compartilhadas entre labs

Normalmente cada lab tem redes próprias (`cl-<slug>-<rede>`) e o container de um
aluno nunca alcança o de outro. Um template pode abrir mão disso:

```yaml
networks:
  - name: sala
    shared: true
    subnet: 10.99.0.0/24
    internal: true
```

A rede passa a se chamar `cl-shared-sala`, sem o slug — é o que faz labs
diferentes caírem na mesma. Três consequências que valem saber:

- **A rede sobrevive aos labs.** Ela não carrega o label `cyberlab.lab.id`, e a
  destruição de um lab só remove redes que o carregam. Um aluno destruir o
  próprio lab não derruba a aula dos outros. Em compensação, ela também não é
  limpa automaticamente: fica no host até alguém rodar `docker network rm`.
- **A sub-rede é obrigatória.** Nas redes por lab ela é preferência, com
  fallback quando a faixa colide. Aqui não há fallback: a faixa é combinada com
  quem varre a rede, e mudar sozinha quebraria a aula sem nenhum sinal.
- **Os apelidos levam o slug.** Numa rede por lab o nó `pc` responde por `pc`.
  Numa compartilhada isso colidiria entre alunos, e o DNS do Docker devolveria
  um deles ao acaso — então ali o apelido é `<slug>-pc`.

## Internet dentro do lab

Só os nós com `egress: true` alcançam a internet. Eles recebem uma segunda
interface numa rede de saída **criada por lab** — não compartilhada —, então dar
internet a um aluno não abre caminho para o lab de outro.

As regras de firewall do host (`deploy/firewall/docker-user.sh`) bloqueiam o
tráfego de container para faixas privadas e para o endpoint de metadados da
nuvem, mantendo a internet pública. Ou seja: `apt install` funciona, alcançar a
rede interna do provedor não.

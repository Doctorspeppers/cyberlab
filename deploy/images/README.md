# Imagens do CyberLab

| Imagem | Base | Tamanho | Para quê |
|---|---|---|---|
| `cyberlab/atacante:1` | `kalilinux/kali-rolling` | 5,14 GB | Exercícios de ataque |
| `cyberlab/dev:1` | `ubuntu:24.04` | 1,83 GB | Aula de desenvolvimento |

Ambas são construídas no servidor e usadas sem registry: `EnsureImage` consulta
a imagem local antes de tentar baixar.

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
docker build -t cyberlab/atacante:1 deploy/images/atacante
```

O provisionador usa a imagem local quando ela existe — `EnsureImage` consulta
antes de baixar —, então isto já funciona **sem registry**. Quando a fase 13
entregar o registry ([#1](https://github.com/Doctorspeppers/cyberlab/issues/1)),
basta marcar e empurrar para que outras máquinas também a usem.

Para uma imagem enxuta, sem o Metasploit, que sozinho passa de 2 GB:

```bash
docker build --build-arg COM_METASPLOIT=false -t cyberlab/atacante:1-enxuta \
  deploy/images/atacante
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
docker build -t cyberlab/atacante:2 deploy/images/atacante
sed -i 's|cyberlab/atacante:1|cyberlab/atacante:2|' templates/*.yml
```

Marcar versão em vez de reusar `:1` evita o pior dos casos: um aluno com a
imagem antiga em cache e outro com a nova, no mesmo exercício, com resultados
diferentes.

## A estação de desenvolvimento

`cyberlab/dev:1` existe para o outro tipo de aula: acompanhar o aluno
programando, não atacando. A de ataque não serve para isso — é Kali com
wordlists e Metasploit e **nenhum runtime**.

```bash
docker build -t cyberlab/dev:1 deploy/images/dev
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

## Internet dentro do lab

Só os nós com `egress: true` alcançam a internet. Eles recebem uma segunda
interface numa rede de saída **criada por lab** — não compartilhada —, então dar
internet a um aluno não abre caminho para o lab de outro.

As regras de firewall do host (`deploy/firewall/docker-user.sh`) bloqueiam o
tráfego de container para faixas privadas e para o endpoint de metadados da
nuvem, mantendo a internet pública. Ou seja: `apt install` funciona, alcançar a
rede interna do provedor não.

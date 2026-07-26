# Imagens do CyberLab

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

## Internet dentro do lab

Só os nós com `egress: true` alcançam a internet. Eles recebem uma segunda
interface numa rede de saída **criada por lab** — não compartilhada —, então dar
internet a um aluno não abre caminho para o lab de outro.

As regras de firewall do host (`deploy/firewall/docker-user.sh`) bloqueiam o
tráfego de container para faixas privadas e para o endpoint de metadados da
nuvem, mantendo a internet pública. Ou seja: `apt install` funciona, alcançar a
rede interna do provedor não.

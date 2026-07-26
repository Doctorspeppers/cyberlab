# Imagem da aula sobre portas e conexões TCP.
#
#   docker build -t cyberlab/aula-portas:1 deploy/images/aula-portas
#
# Os scripts da aula não moram aqui: vêm do repositório público
# github.com/Doctorspeppers/aula-portas. Assim o aluno pode ler o fonte do que
# está rodando — o que é metade da aula — e o material é editável sem mexer na
# plataforma.

FROM ubuntu:24.04

ARG DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    # o nc do dia a dia, e o motivo da aula existir
    netcat-openbsd \
    # ncat tem -e, que o nc do OpenBSD removeu: é o shell reverso clássico
    ncat socat \
    # varrer portas é o tema; o descobrir usa ping, o aluno usa nmap
    nmap iputils-ping iproute2 dnsutils \
    # ver os pacotes da própria conversa passando em claro
    tcpdump \
    # o básico para editar e ler
    bash coreutils git vim nano less ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Uma tag, não `main`. Duas razões: o Docker cacheia a camada do clone e não
# perceberia mudança em `main`, e imagem que muda sozinha entre duas turmas é o
# tipo de problema que só aparece em sala. Script novo = tag nova + rebuild com
# --build-arg AULA_REF=v2.
ARG AULA_REPO=https://github.com/Doctorspeppers/aula-portas
ARG AULA_REF=v3
RUN git clone --depth 1 --branch "$AULA_REF" "$AULA_REPO" /opt/aula && \
    install -m755 /opt/aula/bin/* /usr/local/bin/ && \
    # O repositório fica no container de propósito: `less /opt/aula/bin/descobrir`
    # é parte do exercício.
    rm -rf /opt/aula/.git

# O aluno vai esquecer os três comandos entre uma etapa e outra.
RUN printf '%s\n' \
    '' \
    '  AULA — Portas e conexões' \
    '' \
    '    descobrir            quem está na rede comigo' \
    '    escutar PORTA        abrir uma porta e esperar' \
    '    conectar IP PORTA    ligar na porta de um colega' \
    '' \
    '  O fonte dos três está em /opt/aula/bin — leia, é curto.' \
    '' \
    > /etc/motd

RUN printf '%s\n' \
    'export PS1="\[\e[1;36m\]\h\[\e[0m\]:\[\e[1;34m\]\w\[\e[0m\]\$ "' \
    '[ -f /etc/motd ] && cat /etc/motd' \
    >> /root/.bashrc

WORKDIR /root

# O provisionador cria o container com TTY e stdin abertos, então o shell
# segura o processo em pé esperando o exec.
CMD ["/bin/bash"]

# Estação de ataque com as ferramentas da aula já dentro.
#
# A imagem oficial `kalilinux/kali-rolling` tem 186 MB e é uma casca: traz os
# repositórios do Kali configurados e mais nada — nem `curl`, nem `python3`,
# nem `nmap`. Instalar na hora significaria cada aluno baixando centenas de
# megabytes a cada lab provisionado, com a aula parada esperando o apt.
#
# Construir uma vez e reusar troca isso por um download só, no servidor.
#
#   docker build -t cyberlab/atacante:1 deploy/images/atacante
#
# O provisionador usa a imagem local quando ela existe (EnsureImage consulta
# antes de baixar), então isto já funciona sem registry. Quando a fase 13
# entregar o registry, basta marcar e empurrar.

FROM kalilinux/kali-rolling

# Evita que o apt tente abrir diálogo durante a construção.
ARG DEBIAN_FRONTEND=noninteractive

# Metasploit sozinho passa de 2 GB. Fica opcional para quem quiser uma imagem
# enxuta:  --build-arg COM_METASPLOIT=false
ARG COM_METASPLOIT=true

RUN apt-get update && apt-get install -y --no-install-recommends \
    # --- básico de sistema, que a imagem oficial não traz ---
    ca-certificates curl wget git vim nano less jq tmux procps \
    iproute2 iputils-ping iputils-tracepath dnsutils whois netcat-traditional \
    openssh-client python3 python3-pip \
    \
    # --- reconhecimento ---
    nmap masscan traceroute arping \
    \
    # --- análise de tráfego ---
    tcpdump tshark \
    \
    # --- web ---
    sqlmap nikto gobuster wfuzz whatweb dirb \
    \
    # --- senhas ---
    hydra john hashcat wordlists \
    \
    # --- rede e serviços ---
    smbclient ldap-utils ftp telnet snmp \
    \
    && rm -rf /var/lib/apt/lists/*

RUN if [ "$COM_METASPLOIT" = "true" ]; then \
      apt-get update && \
      apt-get install -y --no-install-recommends metasploit-framework && \
      rm -rf /var/lib/apt/lists/* ; \
    fi

# As wordlists do Kali vêm comprimidas; descompactar aqui evita o aluno
# descobrir isso no meio do exercício.
RUN [ -f /usr/share/wordlists/rockyou.txt.gz ] && \
    gunzip /usr/share/wordlists/rockyou.txt.gz || true

# Um lugar previsível para o aluno deixar o que produzir durante a aula.
RUN mkdir -p /root/trabalho
WORKDIR /root/trabalho

# Sem isto o prompt sai como o hash do container, e o aluno perde a referência
# de onde está quando abre vários terminais.
RUN echo 'export PS1="\[\e[1;31m\]\u@\h\[\e[0m\]:\[\e[1;34m\]\w\[\e[0m\]\$ "' >> /root/.bashrc

# O provisionador cria o container com TTY e stdin abertos, então o shell
# segura o processo em pé esperando o exec do aluno.
CMD ["/bin/bash"]

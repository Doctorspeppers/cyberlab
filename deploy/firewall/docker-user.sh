#!/usr/bin/env bash
#
# Regras de firewall para o host que roda o CyberLab.
#
# O ponto central, e a razão de este arquivo existir:
#
#   A publicação de porta do Docker usa DNAT e é avaliada ANTES das regras do
#   ufw. Um `ufw deny` na porta de um container não bloqueia nada — dá apenas a
#   sensação de que bloqueou. Regras para tráfego de container precisam ir na
#   cadeia DOCKER-USER, que o Docker consulta primeiro e nunca sobrescreve.
#
# O que estas regras impedem: um container de lab — propositalmente vulnerável —
# alcançar a rede interna do provedor, os serviços do próprio host, ou os metadados
# da nuvem. Sem isso, comprometer o DVWA vira comprometer o VPS.
#
# Uso:
#   sudo ./deploy/firewall/docker-user.sh apply
#   sudo ./deploy/firewall/docker-user.sh show
#   sudo ./deploy/firewall/docker-user.sh flush
#
# Para persistir entre reinícios, instale iptables-persistent ou chame este
# script por uma unit systemd com After=docker.service.

set -euo pipefail

CHAIN="DOCKER-USER"

# Faixas que um container de lab não tem motivo legítimo para alcançar.
PRIVATE_RANGES=(
  10.0.0.0/8
  172.16.0.0/12
  192.168.0.0/16
  169.254.0.0/16   # link-local, inclui o endpoint de metadados das nuvens
  127.0.0.0/8
)

require_root() {
  [[ $EUID -eq 0 ]] || { echo "rode como root (sudo)"; exit 1; }
}

apply() {
  require_root

  # Idempotente: limpa as regras próprias antes de recolocá-las, para rodar de
  # novo não empilhar duplicatas.
  flush_own

  # As sub-redes dos labs são criadas dinamicamente, então a regra é escrita
  # em termos de destino, não de origem: qualquer container que tente falar
  # com faixa privada é barrado, exceto o tráfego já estabelecido.
  iptables -I "$CHAIN" 1 -m comment --comment "cyberlab: permite respostas de conexões já abertas" \
    -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN

  local i=2
  for range in "${PRIVATE_RANGES[@]}"; do
    iptables -I "$CHAIN" "$i" -d "$range" \
      -m comment --comment "cyberlab: bloqueia lab -> rede privada" -j DROP
    i=$((i + 1))
  done

  echo "regras aplicadas na cadeia $CHAIN:"
  show
}

show() {
  require_root
  iptables -L "$CHAIN" -n -v --line-numbers
}

flush_own() {
  # Remove só o que este script criou, identificado pelo comentário. Zerar a
  # cadeia inteira apagaria regras de outras ferramentas.
  while iptables -L "$CHAIN" --line-numbers -n | grep -q "cyberlab:"; do
    local line
    line=$(iptables -L "$CHAIN" --line-numbers -n | grep "cyberlab:" | head -1 | awk '{print $1}')
    iptables -D "$CHAIN" "$line"
  done
}

flush() {
  require_root
  flush_own
  echo "regras do cyberlab removidas de $CHAIN"
}

case "${1:-}" in
  apply) apply ;;
  show)  show ;;
  flush) flush ;;
  *)
    echo "uso: $0 apply|show|flush"
    exit 1
    ;;
esac

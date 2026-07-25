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
# alcançar a rede interna do provedor, os serviços do próprio host, ou os
# metadados da nuvem. Sem isso, comprometer o DVWA vira comprometer o VPS.
#
# ARMADILHA que custou caro e está resolvida aqui: filtrar só por destino
# derruba o tráfego de ENTRADA. Depois do DNAT que publica uma porta, o destino
# do pacote é o IP do container — que é privado (172.16/12 nas bridges do
# Docker). Uma regra "-d 172.16.0.0/12 -j DROP" casa com isso e mata toda
# conexão nova vinda de fora, enquanto as já estabelecidas seguem funcionando
# pela regra de conntrack. O sintoma é cruel: o serviço responde de dentro do
# host e some para o mundo.
#
# Por isso cada regra abaixo casa pela INTERFACE DE ENTRADA (a bridge do lab) e
# pela INTERFACE DE SAÍDA (a placa que vai para a internet). Assim ela só vê
# tráfego que o container originou, nunca o que chega para ele.
#
# Uso:
#   sudo ./deploy/firewall/docker-user.sh apply
#   sudo ./deploy/firewall/docker-user.sh show
#   sudo ./deploy/firewall/docker-user.sh test
#   sudo ./deploy/firewall/docker-user.sh flush

set -euo pipefail

CHAIN="DOCKER-USER"
TAG="cyberlab:"

# Faixas que um container de lab não tem motivo legítimo para alcançar.
PRIVATE_RANGES=(
  10.0.0.0/8
  172.16.0.0/12
  192.168.0.0/16
  169.254.0.0/16   # link-local, inclui o endpoint de metadados das nuvens
)

require_root() {
  [[ $EUID -eq 0 ]] || { echo "rode como root (sudo)"; exit 1; }
}

# wan_iface descobre por onde o host fala com a internet.
wan_iface() {
  ip route show default 2>/dev/null | awk '/default/ {print $5; exit}'
}

apply() {
  require_root

  local wan
  wan=$(wan_iface)
  if [[ -z "$wan" ]]; then
    echo "não consegui descobrir a interface de saída (ip route show default)"
    exit 1
  fi
  echo "interface de saída: $wan"

  # Idempotente: limpa as regras próprias antes de recolocá-las.
  flush_own

  # Respostas de conexões já abertas passam sempre. Precisa vir primeiro.
  iptables -I "$CHAIN" 1 -m conntrack --ctstate RELATED,ESTABLISHED \
    -m comment --comment "$TAG respostas de conexões já abertas" -j RETURN

  # Bloqueia apenas o que SAI de uma bridge do Docker em direção à internet e
  # tem como destino uma faixa privada. Tráfego de entrada chega por $wan e
  # nunca casa com -i br-+, então continua passando.
  local i=2
  for range in "${PRIVATE_RANGES[@]}"; do
    for in_if in "br-+" "docker0"; do
      iptables -I "$CHAIN" "$i" -i "$in_if" -o "$wan" -d "$range" \
        -m comment --comment "$TAG lab -> rede privada" -j DROP
      i=$((i + 1))
    done
  done

  echo "regras aplicadas:"
  show
}

show() {
  require_root
  iptables -L "$CHAIN" -n -v --line-numbers
}

# test confirma as duas propriedades que importam, em vez de só listar regras:
# o container não alcança rede privada, e continua alcançando a internet.
test_rules() {
  require_root
  command -v docker >/dev/null || { echo "docker não encontrado"; exit 1; }

  echo "de dentro de um container:"
  docker run --rm alpine sh -c '
    ping -c1 -W3 192.168.1.1      >/dev/null 2>&1 && echo "  rede privada: ALCANÇOU (regra falhou)" || echo "  rede privada: bloqueada"
    ping -c1 -W3 169.254.169.254  >/dev/null 2>&1 && echo "  metadados:    ALCANÇOU (regra falhou)" || echo "  metadados:    bloqueados"
    ping -c1 -W3 1.1.1.1          >/dev/null 2>&1 && echo "  internet:     ok" || echo "  internet:     QUEBRADA (regra ampla demais)"
  ' 2>/dev/null
}

flush_own() {
  # Remove só o que este script criou, identificado pelo comentário. Zerar a
  # cadeia inteira apagaria regras de outras ferramentas.
  while iptables -L "$CHAIN" --line-numbers -n 2>/dev/null | grep -q "$TAG"; do
    local line
    line=$(iptables -L "$CHAIN" --line-numbers -n | grep "$TAG" | head -1 | awk '{print $1}')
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
  test)  test_rules ;;
  flush) flush ;;
  *)
    echo "uso: $0 apply|show|test|flush"
    exit 1
    ;;
esac

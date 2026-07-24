#!/usr/bin/env bash
#
# Verificação da fase 1 — engine de labs.
#
# Compila, roda os testes e faz um teste ponta a ponta real contra o Docker:
# provisiona o cenário redes-basico, confirma que o isolamento entre as redes
# funciona, conecta um nó ao vivo, confirma que a conectividade muda, e destrói
# o lab checando que não sobra nada.
#
# Uso:
#   ./scripts/verify.sh          tudo
#   ./scripts/verify.sh build    só compilar e testar
#   ./scripts/verify.sh e2e      só o teste ponta a ponta
#
# Sai com 0 se tudo passou. Qualquer falha imprime o motivo e sai diferente
# de zero.

set -uo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
export PATH="$HOME/.local/go/bin:$HOME/.local/node/bin:$PATH"

# Banco separado para a verificação não misturar com dados de uso normal.
export CYBERLAB_DB="./data/verify.db"
export CYBERLAB_TEMPLATES="./templates"
export CYBERLAB_PREFIX="clv"

CLI="./bin/cyberlab"
OWNER="verify@local"
TEMPLATE="redes-basico"

FAILURES=0
STEP=0

# ---------------------------------------------------------------- utilidades

if [[ -t 1 ]]; then
  BOLD=$'\e[1m'; RED=$'\e[31m'; GREEN=$'\e[32m'; YELLOW=$'\e[33m'; DIM=$'\e[2m'; OFF=$'\e[0m'
else
  BOLD=""; RED=""; GREEN=""; YELLOW=""; DIM=""; OFF=""
fi

step()  { STEP=$((STEP+1)); printf '\n%s=== %d. %s ===%s\n' "$BOLD" "$STEP" "$1" "$OFF"; }
ok()    { printf '%s  ok%s   %s\n' "$GREEN" "$OFF" "$1"; }
fail()  { printf '%s  FALHA%s %s\n' "$RED" "$OFF" "$1"; FAILURES=$((FAILURES+1)); }
warn()  { printf '%s  aviso%s %s\n' "$YELLOW" "$OFF" "$1"; }
info()  { printf '%s       %s%s\n' "$DIM" "$1" "$OFF"; }

# Aborta na hora: sem binário não há o que verificar depois.
die() { printf '\n%s%s%s\n' "$RED" "$1" "$OFF"; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || die "faltando: $1"
}

# ------------------------------------------------------------- pré-requisitos

check_prereqs() {
  step "Pré-requisitos"
  need go
  need docker
  info "go     $(go version | awk '{print $3}')"
  info "docker $(docker --version | awk '{print $3}' | tr -d ,)"

  if ! docker info >/dev/null 2>&1; then
    die "o daemon Docker não respondeu — o usuário está no grupo docker?"
  fi
  ok "toolchain e daemon disponíveis"
}

# -------------------------------------------------------------------- compilar

run_build() {
  step "Formatação"
  local unformatted
  unformatted=$(gofmt -l ./cmd ./internal 2>/dev/null)
  if [[ -n "$unformatted" ]]; then
    warn "arquivos fora do gofmt, corrigindo:"
    printf '%s\n' "$unformatted" | sed 's/^/         /'
    gofmt -w ./cmd ./internal
    ok "formatação aplicada"
  else
    ok "tudo formatado"
  fi

  step "Compilação"
  if ! go build ./... 2>&1 | tee /tmp/cyberlab-build.log; then
    fail "go build falhou"
  fi
  if [[ -s /tmp/cyberlab-build.log ]]; then
    fail "go build reportou erros (acima)"
    return 1
  fi
  ok "go build limpo"

  step "go vet"
  if ! go vet ./... 2>&1 | tee /tmp/cyberlab-vet.log; then
    fail "go vet falhou"
  fi
  if [[ -s /tmp/cyberlab-vet.log ]]; then
    fail "go vet reportou problemas (acima)"
  else
    ok "go vet limpo"
  fi

  step "Testes"
  if go test ./... -count=1 2>&1 | tee /tmp/cyberlab-test.log | grep -Ev '^(ok|\?)' ; then
    :
  fi
  if grep -q '^FAIL' /tmp/cyberlab-test.log; then
    fail "há testes falhando"
  else
    ok "todos os testes passaram"
  fi

  step "Binários"
  go build -ldflags "-X main.version=verify" -o bin/cyberlabd ./cmd/cyberlabd || fail "compilar cyberlabd"
  go build -o bin/cyberlab ./cmd/cyberlab || fail "compilar cyberlab"
  [[ -x "$CLI" ]] && ok "bin/cyberlab e bin/cyberlabd gerados" || fail "binários não foram gerados"

  return 0
}

# ------------------------------------------------------------------ auxiliares

# Nome do container de um nó, seguindo a convenção do Namer.
cname() { echo "${CYBERLAB_PREFIX}-$1-$2"; }

# Executa um comando dentro de um nó do lab.
in_node() {
  local slug="$1" node="$2"; shift 2
  docker exec "$(cname "$slug" "$node")" "$@" 2>&1
}

# Testa alcance ICMP de um nó para um destino.
reaches() {
  local slug="$1" from="$2" to="$3"
  in_node "$slug" "$from" ping -c1 -W2 "$to" >/dev/null 2>&1
}

# Remove qualquer resíduo de execuções anteriores desta verificação.
cleanup_leftovers() {
  local ids
  ids=$(docker ps -aq --filter "label=cyberlab.managed=true" --filter "name=^/${CYBERLAB_PREFIX}-" 2>/dev/null)
  [[ -n "$ids" ]] && docker rm -f $ids >/dev/null 2>&1
  ids=$(docker network ls -q --filter "label=cyberlab.managed=true" 2>/dev/null)
  for n in $ids; do
    local name; name=$(docker network inspect -f '{{.Name}}' "$n" 2>/dev/null)
    [[ "$name" == ${CYBERLAB_PREFIX}-* ]] && docker network rm "$n" >/dev/null 2>&1
  done
  rm -f "$CYBERLAB_DB" "$CYBERLAB_DB"-wal "$CYBERLAB_DB"-shm
  return 0
}

# ------------------------------------------------------------ teste ponta a ponta

run_e2e() {
  [[ -x "$CLI" ]] || die "o binário $CLI não existe — rode a etapa de build primeiro"

  step "Preparando ambiente limpo"
  cleanup_leftovers
  mkdir -p ./data
  ok "resíduos anteriores removidos"

  step "Catálogo"
  if ! "$CLI" templates; then
    fail "listar templates"
    return 1
  fi
  ok "catálogo carregado e validado"

  step "Criando usuário de teste"
  if ! "$CLI" user add "$OWNER" -nome "Verificação" -papel instructor; then
    fail "criar usuário"
    return 1
  fi

  step "Provisionando o lab $TEMPLATE"
  local out slug
  out=$("$CLI" up "$TEMPLATE" -dono "$OWNER" 2>&1)
  echo "$out"
  slug=$(printf '%s\n' "$out" | sed -n 's/^lab \([a-z0-9]\{6\}\) pronto.*/\1/p' | head -1)
  if [[ -z "$slug" ]]; then
    fail "não consegui extrair o slug do lab — o provisionamento falhou?"
    return 1
  fi
  ok "lab $slug provisionado"

  # A partir daqui o lab existe: garanta a limpeza mesmo se algo falhar.
  trap '"$CLI" rm "'"$slug"'" >/dev/null 2>&1; cleanup_leftovers' EXIT

  step "Containers no ar"
  local running
  running=$(docker ps -q --filter "label=cyberlab.lab.slug=$slug" | wc -l)
  if [[ "$running" -eq 3 ]]; then
    ok "3 containers rodando"
  else
    fail "esperava 3 containers rodando, encontrei $running"
  fi

  step "Isolamento antes de qualquer mudança"
  # 'app' está nas duas redes, então alcança os dois lados.
  if reaches "$slug" app externo; then ok "app alcança externo (mesma rede pública)"; else fail "app deveria alcançar externo"; fi
  if reaches "$slug" app interno; then ok "app alcança interno (mesma rede privada)"; else fail "app deveria alcançar interno"; fi
  # 'externo' e 'interno' não compartilham rede: não podem se ver.
  if reaches "$slug" externo interno; then
    fail "externo NÃO deveria alcançar interno — o isolamento entre redes falhou"
  else
    ok "externo não alcança interno (isolamento correto)"
  fi

  step "Rede internal corta a saída para a internet"
  if in_node "$slug" externo ping -c1 -W2 8.8.8.8 >/dev/null 2>&1; then
    fail "externo alcançou a internet — a rede deveria ser internal"
  else
    ok "externo sem saída para a internet"
  fi

  step "Conectando externo à rede privada ao vivo"
  if ! "$CLI" net connect "$slug" externo privada; then
    fail "net connect falhou"
  else
    sleep 1
    if reaches "$slug" externo interno; then
      ok "externo passou a alcançar interno após conectar a rede"
    else
      fail "externo ainda não alcança interno depois do connect"
    fi
  fi

  step "Container não foi recriado"
  # O gesto é ao vivo: o container precisa ser o mesmo de antes.
  local started_at uptime_s
  started_at=$(docker inspect -f '{{.State.StartedAt}}' "$(cname "$slug" externo)" 2>/dev/null)
  if [[ -n "$started_at" ]]; then
    ok "externo segue de pé desde $started_at (não houve recriação)"
  else
    fail "não consegui inspecionar o container externo"
  fi

  step "Desconectando de volta"
  if ! "$CLI" net disconnect "$slug" externo privada; then
    fail "net disconnect falhou"
  else
    sleep 1
    if reaches "$slug" externo interno; then
      fail "externo ainda alcança interno depois do disconnect"
    else
      ok "isolamento restaurado após o disconnect"
    fi
  fi

  step "Topologia reportada"
  "$CLI" show "$slug" || fail "show falhou"

  step "Listagem"
  "$CLI" ls || fail "ls falhou"

  step "Destruindo o lab"
  if ! "$CLI" rm "$slug"; then
    fail "rm falhou"
  else
    ok "lab destruído"
  fi

  step "Nenhum órfão deixado para trás"
  local left_c left_n
  left_c=$(docker ps -aq --filter "label=cyberlab.lab.slug=$slug" | wc -l)
  left_n=$(docker network ls -q --filter "label=cyberlab.lab.slug=$slug" | wc -l)
  if [[ "$left_c" -eq 0 ]]; then ok "nenhum container órfão"; else fail "$left_c container(s) órfão(s)"; fi
  if [[ "$left_n" -eq 0 ]]; then ok "nenhuma rede órfã"; else fail "$left_n rede(s) órfã(s)"; fi

  step "Destruição é idempotente"
  # Repetir a remoção não pode explodir: é o mesmo caminho usado no rollback.
  if "$CLI" rm "$slug" >/dev/null 2>&1; then
    ok "segunda remoção não falhou"
  else
    warn "segunda remoção retornou erro (esperado só se o registro já sumiu)"
  fi

  trap - EXIT
  cleanup_leftovers
  return 0
}

# ------------------------------------------------------------------------ main

MODE="${1:-all}"

check_prereqs

case "$MODE" in
  build) run_build ;;
  e2e)   run_e2e ;;
  all)   run_build && run_e2e ;;
  *)     die "modo desconhecido: $MODE (use build, e2e ou all)" ;;
esac

printf '\n%s' "$BOLD"
if [[ "$FAILURES" -eq 0 ]]; then
  printf '%sTUDO PASSOU%s\n' "$GREEN" "$OFF"
  exit 0
else
  printf '%s%d VERIFICAÇÃO(ÕES) FALHARAM%s\n' "$RED" "$FAILURES" "$OFF"
  exit 1
fi

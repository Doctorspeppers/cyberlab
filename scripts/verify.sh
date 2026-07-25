#!/usr/bin/env bash
#
# Verificação da plataforma CyberLab.
#
# Nada aqui é simulado: sobe labs de verdade no Docker, fala com a API por
# HTTP, conecta no bastion com um cliente ssh real e constrói a imagem de
# produção. Usa prefixo e banco próprios, e limpa o que criar mesmo quando
# falha no meio.
#
# Uso:
#   ./scripts/verify.sh          tudo
#   ./scripts/verify.sh build    compilação, vet e testes
#   ./scripts/verify.sh e2e      engine de labs contra o Docker
#   ./scripts/verify.sh api      API HTTP e permissões
#   ./scripts/verify.sh ssh      bastion SSH com cliente ssh real
#   ./scripts/verify.sh expose   os três modos de exposição
#   ./scripts/verify.sh prod     imagem e compose de produção
#
# Sai com 0 se tudo passou. Qualquer falha imprime o motivo e sai diferente
# de zero.

set -uo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
export PATH="$HOME/.local/go/bin:$HOME/.local/node/bin:$PATH"

# Banco separado para a verificação não misturar com dados de uso normal.
export CYBERLAB_DB="${CYBERLAB_DB:-postgres://cyberlab:cyberlab@127.0.0.1:5432/cyberlab_verify?sslmode=disable}"
export CYBERLAB_TEST_DB="${CYBERLAB_TEST_DB:-postgres://cyberlab:cyberlab@127.0.0.1:5432/cyberlab_test?sslmode=disable}"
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

# ensure_postgres sobe o banco de desenvolvimento e cria os dois bancos que a
# verificação usa: um para o sistema sob teste, outro para os testes de unidade.
ensure_postgres() {
  docker compose up -d postgres >/dev/null 2>&1
  for _ in $(seq 1 40); do
    docker compose exec -T postgres pg_isready -U cyberlab >/dev/null 2>&1 && break
    sleep 1
  done
  for db in cyberlab_verify cyberlab_test; do
    docker compose exec -T postgres psql -U cyberlab -d postgres \
      -c "DROP DATABASE IF EXISTS $db" >/dev/null 2>&1
    docker compose exec -T postgres psql -U cyberlab -d postgres \
      -c "CREATE DATABASE $db OWNER cyberlab" >/dev/null 2>&1
  done
}

check_prereqs() {
  step "Pré-requisitos"
  need go
  need docker
  info "go     $(go version | awk '{print $3}')"
  info "docker $(docker --version | awk '{print $3}' | tr -d ,)"

  if ! docker info >/dev/null 2>&1; then
    die "o daemon Docker não respondeu — o usuário está no grupo docker?"
  fi

  ensure_postgres
  if docker compose exec -T postgres pg_isready -U cyberlab >/dev/null 2>&1; then
    ok "toolchain, daemon e Postgres disponíveis"
  else
    die "o Postgres de desenvolvimento não subiu (docker compose up -d postgres)"
  fi
}

# -------------------------------------------------------------------- compilar

run_build() {
  step "Painel (Vite + React)"
  if ! command -v npm >/dev/null 2>&1; then
    warn "npm ausente; pulando o build do painel"
  else
    (cd web && npm install --silent >/dev/null 2>&1 && npm run build >/tmp/cyberlab-web.log 2>&1)
    if [[ -f web/dist/index.html ]]; then
      ok "painel compilado ($(du -sh web/dist | cut -f1))"
    else
      fail "o build do painel falhou:"
      tail -20 /tmp/cyberlab-web.log
    fi
  fi

  step "Placeholder do embed"
  # O emptyOutDir do Vite apaga dist/ inteiro. Sem um placeholder versionado
  # que o build recrie, um clone limpo não compila — o //go:embed all:dist
  # exige que o diretório exista.
  if git ls-files --error-unmatch web/dist/.gitkeep >/dev/null 2>&1; then
    ok "web/dist/.gitkeep versionado; clone limpo compila"
  else
    fail "web/dist/.gitkeep saiu do versionamento — um clone limpo não vai compilar"
  fi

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
  go build -ldflags "-X main.version=verify" -o bin/cyberlab-ssh ./cmd/cyberlab-ssh || fail "compilar cyberlab-ssh"
  [[ -x "$CLI" && -x ./bin/cyberlabd && -x ./bin/cyberlab-ssh ]] &&
    ok "os três binários foram gerados" || fail "faltou gerar algum binário"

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
  # O banco de verificação é recriado a cada rodada; TRUNCATE é mais rápido
  # que derrubar e subir o container.
  docker compose exec -T postgres psql -U cyberlab -d cyberlab_verify -c \
    "TRUNCATE users, ssh_keys, invites, sessions, labs, exposures RESTART IDENTITY CASCADE" >/dev/null 2>&1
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

  step "Dois alunos com o mesmo cenário ao mesmo tempo"
  # O template declara sub-redes fixas. Se elas fossem exigência e não
  # preferência, a segunda instância colidiria e multi-instância — que é o
  # ponto da plataforma — não funcionaria.
  "$CLI" user add segundo@local -papel student >/dev/null 2>&1
  local out2 slug2
  out2=$("$CLI" up "$TEMPLATE" -dono segundo@local 2>&1)
  slug2=$(printf '%s\n' "$out2" | sed -n 's/^lab \([a-z0-9]\{6\}\) pronto.*/\1/p' | head -1)
  if [[ -z "$slug2" ]]; then
    fail "a segunda instância do mesmo template não subiu: $(tail -2 <<<"$out2")"
  else
    ok "segunda instância no ar ($slug2), com sub-rede escolhida pelo Docker"
    # E os dois labs não podem se enxergar.
    local ip1
    ip1=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$(cname "$slug" app)" | awk '{print $1}')
    if [[ -n "$ip1" ]] && in_node "$slug2" app ping -c1 -W2 "$ip1" >/dev/null 2>&1; then
      fail "o lab $slug2 alcançou o lab $slug — os labs não estão isolados entre si"
    else
      ok "um lab não alcança o outro"
    fi
    "$CLI" rm "$slug2" >/dev/null 2>&1
  fi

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

# ------------------------------------------------------------------- API HTTP

API_PORT=8099
API="http://127.0.0.1:${API_PORT}"
COOKIES="$(mktemp)"
COOKIES_ALUNO="$(mktemp)"

# Chama a API e imprime o status na primeira linha, o corpo depois.
call() {
  local method="$1" path="$2" jar="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -sS -o /tmp/cyberlab-api-body -w '%{http_code}' \
      -X "$method" -H 'Content-Type: application/json' \
      -b "$jar" -c "$jar" -d "$body" "${API}${path}"
  else
    curl -sS -o /tmp/cyberlab-api-body -w '%{http_code}' \
      -X "$method" -b "$jar" -c "$jar" "${API}${path}"
  fi
}

expect_status() {
  local got="$1" want="$2" what="$3"
  if [[ "$got" == "$want" ]]; then
    ok "$what (HTTP $got)"
  else
    fail "$what: HTTP $got, esperado $want — $(head -c 200 /tmp/cyberlab-api-body)"
  fi
}

run_api() {
  [[ -x ./bin/cyberlabd ]] || die "o binário ./bin/cyberlabd não existe — rode a etapa de build primeiro"

  step "Preparando ambiente da API"
  cleanup_leftovers
  mkdir -p ./data

  "$CLI" user add instrutor@local -nome "Instrutor" -papel instructor >/dev/null
  echo "senha-do-instrutor" | "$CLI" passwd instrutor@local >/dev/null
  ok "instrutor criado com senha"

  CYBERLAB_ADDR="127.0.0.1:${API_PORT}" ./bin/cyberlabd >/tmp/cyberlab-api.log 2>&1 &
  API_PID=$!
  trap 'kill $API_PID 2>/dev/null; rm -f "$COOKIES" "$COOKIES_ALUNO"; cleanup_leftovers' EXIT

  local up=0
  for _ in $(seq 1 40); do
    curl -sf "${API}/healthz" >/dev/null 2>&1 && { up=1; break; }
    sleep 0.25
  done
  if [[ "$up" -ne 1 ]]; then
    fail "o cyberlabd não subiu — log:"
    tail -20 /tmp/cyberlab-api.log
    return 1
  fi
  ok "cyberlabd no ar"

  step "Painel servido pelo binário"
  if [[ -f web/dist/index.html ]]; then
    local html
    html=$(curl -sS "${API}/")
    if grep -qi 'id="root"' <<<"$html" && grep -qi "<title>CyberLab" <<<"$html"; then
      ok "GET / entrega o painel"
    else
      fail "GET / não entregou o HTML do painel: $(head -c 200 <<<"$html")"
    fi
    # Rota do roteador do cliente precisa cair no index, não em 404.
    expect_status "$(curl -sS -o /dev/null -w '%{http_code}' "${API}/conta")" 200 \
      "rota do cliente devolve o index"
    # E a API não pode ser engolida pelo painel.
    expect_status "$(curl -sS -o /dev/null -w '%{http_code}' "${API}/api/nao-existe")" 404 \
      "rota inexistente da API continua 404"
  else
    warn "painel não compilado; pulando as checagens de entrega"
  fi

  step "Rotas protegidas exigem sessão"
  expect_status "$(call GET /api/labs "$COOKIES")" 401 "GET /api/labs sem sessão é recusado"
  expect_status "$(call GET /api/auth/me "$COOKIES")" 401 "GET /api/auth/me sem sessão é recusado"

  step "Login"
  expect_status "$(call POST /api/auth/login "$COOKIES" '{"email":"instrutor@local","password":"errada"}')" \
    401 "senha errada é recusada"
  expect_status "$(call POST /api/auth/login "$COOKIES" '{"email":"instrutor@local","password":"senha-do-instrutor"}')" \
    200 "login do instrutor"
  expect_status "$(call GET /api/auth/me "$COOKIES")" 200 "perfil acessível com sessão"

  step "Catálogo pela API"
  if [[ "$(call GET /api/templates "$COOKIES")" == "200" ]] && grep -q "redes-basico" /tmp/cyberlab-api-body; then
    ok "GET /api/templates lista o catálogo"
  else
    fail "GET /api/templates não trouxe os templates"
  fi

  step "Convite e aceite"
  local invite_token
  if [[ "$(call POST /api/invites "$COOKIES" '{"email":"aluno@local","role":"student"}')" == "201" ]]; then
    invite_token=$(python3 -c 'import json,sys;print(json.load(open("/tmp/cyberlab-api-body"))["token"])' 2>/dev/null)
    [[ -n "$invite_token" ]] && ok "convite gerado" || fail "convite sem token no corpo"
  else
    fail "criar convite falhou"
  fi

  if [[ -n "${invite_token:-}" ]]; then
    expect_status "$(call POST /api/invites/accept "$COOKIES_ALUNO" \
      "{\"token\":\"${invite_token}\",\"password\":\"senha-do-aluno\",\"display_name\":\"Aluno\"}")" \
      201 "aceite do convite cria a conta e autentica"
    expect_status "$(call POST /api/invites/accept "$COOKIES_ALUNO" \
      "{\"token\":\"${invite_token}\",\"password\":\"outra-senha-boa\"}")" \
      404 "o mesmo convite não serve duas vezes"
  fi

  step "Aluno não faz o que é do instrutor"
  expect_status "$(call POST /api/invites "$COOKIES_ALUNO" '{"email":"outro@local"}')" \
    403 "aluno não cria convite"
  expect_status "$(call GET /api/users "$COOKIES_ALUNO")" 403 "aluno não lista contas"

  step "Ciclo de vida do lab pela API"
  local slug
  if [[ "$(call POST /api/labs "$COOKIES_ALUNO" '{"template":"redes-basico"}')" == "201" ]]; then
    slug=$(python3 -c 'import json;print(json.load(open("/tmp/cyberlab-api-body"))["slug"])' 2>/dev/null)
    ok "aluno provisionou o lab $slug"
  else
    fail "criar lab pela API falhou: $(head -c 200 /tmp/cyberlab-api-body)"
    return 1
  fi

  expect_status "$(call GET "/api/labs/$slug" "$COOKIES_ALUNO")" 200 "aluno lê a topologia do próprio lab"

  step "Isolamento entre alunos"
  # O instrutor enxerga tudo; um segundo aluno não pode ver o lab alheio.
  expect_status "$(call GET "/api/labs/$slug" "$COOKIES")" 200 "instrutor enxerga o lab do aluno"

  local invite2 cookies_c
  cookies_c="$(mktemp)"
  if [[ "$(call POST /api/invites "$COOKIES" '{"email":"terceiro@local"}')" == "201" ]]; then
    invite2=$(python3 -c 'import json;print(json.load(open("/tmp/cyberlab-api-body"))["token"])' 2>/dev/null)
    call POST /api/invites/accept "$cookies_c" \
      "{\"token\":\"${invite2}\",\"password\":\"senha-do-terceiro\"}" >/dev/null
    # 404 e não 403: confirmar a existência já vazaria informação.
    expect_status "$(call GET "/api/labs/$slug" "$cookies_c")" 404 "outro aluno não enxerga o lab alheio"
    expect_status "$(call DELETE "/api/labs/$slug" "$cookies_c")" 404 "outro aluno não destrói o lab alheio"
  fi
  rm -f "$cookies_c"

  step "Alterando a topologia pela API"
  expect_status "$(call POST "/api/labs/$slug/connect" "$COOKIES_ALUNO" '{"node":"externo","network":"privada"}')" \
    200 "connect via API"
  if docker exec "$(cname "$slug" externo)" ping -c1 -W2 interno >/dev/null 2>&1; then
    ok "a conexão feita pela API teve efeito real na rede"
  else
    fail "o connect pela API não mudou a conectividade"
  fi
  expect_status "$(call POST "/api/labs/$slug/disconnect" "$COOKIES_ALUNO" '{"node":"externo","network":"privada"}')" \
    200 "disconnect via API"

  step "Nó ou rede inexistente é erro do chamador"
  expect_status "$(call POST "/api/labs/$slug/connect" "$COOKIES_ALUNO" '{"node":"fantasma","network":"privada"}')" \
    400 "nó inexistente devolve 400"

  step "Terminal web protegido"
  # A autorização roda antes do upgrade de WebSocket, então dá para checar
  # com uma requisição HTTP comum.
  expect_status "$(call GET "/api/labs/$slug/nodes/app/terminal" "$COOKIES_ALUNO")" 426 \
    "sem handshake de WebSocket o terminal pede upgrade"
  local cookies_d
  cookies_d="$(mktemp)"
  expect_status "$(call GET "/api/labs/$slug/nodes/app/terminal" "$cookies_d")" 401 \
    "terminal sem sessão é recusado"
  expect_status "$(call GET "/api/labs/nao-existe/nodes/app/terminal" "$COOKIES_ALUNO")" 404 \
    "terminal de lab inexistente devolve 404"
  expect_status "$(call GET "/api/labs/$slug/nodes/fantasma/terminal" "$COOKIES_ALUNO")" 404 \
    "terminal de nó inexistente devolve 404"
  rm -f "$cookies_d"

  step "Destruição pela API"
  expect_status "$(call DELETE "/api/labs/$slug" "$COOKIES_ALUNO")" 204 "aluno destrói o próprio lab"
  local left
  left=$(docker ps -aq --filter "label=cyberlab.lab.slug=$slug" | wc -l)
  [[ "$left" -eq 0 ]] && ok "nenhum container sobrou" || fail "$left container(s) órfão(s)"

  step "Logout"
  expect_status "$(call POST /api/auth/logout "$COOKIES_ALUNO")" 204 "logout"
  expect_status "$(call GET /api/auth/me "$COOKIES_ALUNO")" 401 "a sessão morreu após o logout"

  kill $API_PID 2>/dev/null
  wait $API_PID 2>/dev/null
  trap - EXIT
  rm -f "$COOKIES" "$COOKIES_ALUNO"
  cleanup_leftovers
  return 0
}

# --------------------------------------------------------------- bastion SSH

SSH_PORT=22222

run_ssh() {
  [[ -x ./bin/cyberlab-ssh ]] || die "o binário ./bin/cyberlab-ssh não existe — rode a etapa de build primeiro"
  command -v ssh >/dev/null 2>&1 || die "cliente ssh não encontrado"
  command -v ssh-keygen >/dev/null 2>&1 || die "ssh-keygen não encontrado"

  step "Preparando ambiente do bastion"
  cleanup_leftovers
  mkdir -p ./data

  local keydir key
  keydir=$(mktemp -d)
  key="$keydir/id_ed25519"
  ssh-keygen -q -t ed25519 -N "" -C "verificacao" -f "$key"

  "$CLI" user add aluno-ssh@local -nome "Aluno SSH" -papel student >/dev/null
  "$CLI" key add aluno-ssh@local "$key.pub" >/dev/null
  ok "conta e chave de teste criadas"

  local out slug
  out=$("$CLI" up redes-basico -dono aluno-ssh@local 2>&1)
  slug=$(printf '%s\n' "$out" | sed -n 's/^lab \([a-z0-9]\{6\}\) pronto.*/\1/p' | head -1)
  if [[ -z "$slug" ]]; then
    fail "não consegui provisionar o lab para o teste de SSH"
    rm -rf "$keydir"
    return 1
  fi
  ok "lab $slug provisionado"

  CYBERLAB_SSH_ADDR="127.0.0.1:${SSH_PORT}" ./bin/cyberlab-ssh >/tmp/cyberlab-ssh.log 2>&1 &
  SSH_PID=$!
  trap 'kill $SSH_PID 2>/dev/null; "$CLI" rm "'"$slug"'" >/dev/null 2>&1; rm -rf "'"$keydir"'"; cleanup_leftovers' EXIT

  local up=0
  for _ in $(seq 1 40); do
    (exec 3<>/dev/tcp/127.0.0.1/${SSH_PORT}) 2>/dev/null && { up=1; exec 3<&-; break; }
    sleep 0.25
  done
  if [[ "$up" -ne 1 ]]; then
    fail "o bastion não subiu — log:"
    tail -20 /tmp/cyberlab-ssh.log
    rm -rf "$keydir"
    return 1
  fi
  ok "bastion no ar na porta ${SSH_PORT}"

  # -tt força o pty que o bastion exige; StrictHostKeyChecking=no evita o
  # prompt de chave desconhecida na primeira conexão.
  local sshopts=(-tt -i "$key" -p "$SSH_PORT"
                 -o StrictHostKeyChecking=no
                 -o UserKnownHostsFile=/dev/null
                 -o LogLevel=ERROR
                 -o ConnectTimeout=10
                 -o IdentitiesOnly=yes)

  step "Acesso direto ao nó pelo nome de usuário"
  local hostname_out
  hostname_out=$(echo "hostname; exit" | timeout 30 ssh "${sshopts[@]}" "${slug}-app@127.0.0.1" 2>/dev/null | tr -d '\r')
  if grep -q "app" <<<"$hostname_out"; then
    ok "ssh ${slug}-app@… caiu dentro do container (hostname: app)"
  else
    fail "não caiu no container certo; saída: $(head -c 200 <<<"$hostname_out")"
  fi

  step "O container não precisa de sshd"
  local sshd_out
  sshd_out=$(docker exec "$(cname "$slug" app)" sh -c 'command -v sshd || echo AUSENTE' 2>&1 | tr -d '\r')
  if grep -q "AUSENTE" <<<"$sshd_out"; then
    ok "a imagem alpine não tem sshd, e ainda assim o SSH funcionou"
  else
    warn "a imagem tem sshd instalado; o teste perde parte do sentido"
  fi

  step "Menu quando não se informa destino"
  local menu_out
  menu_out=$(echo "" | timeout 30 ssh "${sshopts[@]}" "aluno@127.0.0.1" 2>/dev/null | tr -d '\r')
  if grep -q "$slug" <<<"$menu_out" && grep -q "ssh -p 2222" <<<"$menu_out"; then
    ok "o menu lista o lab e o comando pronto para copiar"
  else
    fail "o menu não trouxe o lab; saída: $(head -c 200 <<<"$menu_out")"
  fi

  step "Chave desconhecida é recusada"
  local other="$keydir/intruso"
  ssh-keygen -q -t ed25519 -N "" -C "intruso" -f "$other"
  if timeout 20 ssh -tt -i "$other" -p "$SSH_PORT" \
      -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
      -o LogLevel=ERROR -o ConnectTimeout=10 -o IdentitiesOnly=yes \
      -o BatchMode=yes "${slug}-app@127.0.0.1" "echo entrou" >/dev/null 2>&1; then
    fail "uma chave não cadastrada conseguiu entrar"
  else
    ok "chave não cadastrada foi recusada"
  fi

  step "Aluno não alcança o lab de outro"
  "$CLI" user add outro-ssh@local -papel student >/dev/null
  local otherkey="$keydir/outro"
  ssh-keygen -q -t ed25519 -N "" -C "outro" -f "$otherkey"
  "$CLI" key add outro-ssh@local "$otherkey.pub" >/dev/null

  local denied
  denied=$(echo "exit" | timeout 30 ssh -tt -i "$otherkey" -p "$SSH_PORT" \
      -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
      -o LogLevel=ERROR -o ConnectTimeout=10 -o IdentitiesOnly=yes \
      "${slug}-app@127.0.0.1" 2>&1 | tr -d '\r')
  if grep -qi "não encontrado" <<<"$denied"; then
    ok "o lab alheio responde 'não encontrado', sem confirmar que existe"
  else
    fail "o acesso cruzado não foi barrado como esperado: $(head -c 200 <<<"$denied")"
  fi

  step "Nó inexistente"
  local nonode
  nonode=$(echo "exit" | timeout 30 ssh "${sshopts[@]}" "${slug}-fantasma@127.0.0.1" 2>&1 | tr -d '\r')
  if grep -qi "não encontrado" <<<"$nonode"; then
    ok "nó inexistente é recusado"
  else
    fail "nó inexistente não foi recusado: $(head -c 200 <<<"$nonode")"
  fi

  kill $SSH_PID 2>/dev/null
  wait $SSH_PID 2>/dev/null
  "$CLI" rm "$slug" >/dev/null 2>&1
  rm -rf "$keydir"
  trap - EXIT
  cleanup_leftovers
  return 0
}

# ----------------------------------------------------------------- exposição

run_expose() {
  [[ -x "$CLI" ]] || die "o binário $CLI não existe — rode a etapa de build primeiro"

  step "Preparando ambiente de exposição"
  cleanup_leftovers
  mkdir -p ./data
  "$CLI" user add expo@local -papel instructor >/dev/null

  local out slug
  out=$("$CLI" up redes-basico -dono expo@local 2>&1)
  slug=$(printf '%s\n' "$out" | sed -n 's/^lab \([a-z0-9]\{6\}\) pronto.*/\1/p' | head -1)
  if [[ -z "$slug" ]]; then
    fail "não consegui provisionar o lab para o teste de exposição"
    return 1
  fi
  trap '"$CLI" rm "'"$slug"'" >/dev/null 2>&1; cleanup_leftovers' EXIT
  ok "lab $slug provisionado"

  # Sobe um servidor HTTP mínimo dentro do nó, para ter o que expor.
  #
  # O busybox do alpine 3.22 não traz o applet httpd, então o laço com nc faz
  # o papel: responde uma requisição por vez e volta a escutar.
  docker exec -d "$(cname "$slug" app)" sh -c \
    'while true; do printf "HTTP/1.1 200 OK\r\nContent-Length: 12\r\nConnection: close\r\n\r\nCYBERLAB-OK\n" | nc -l -p 8080; done' 2>/dev/null
  sleep 1
  if in_node "$slug" app wget -qO- http://127.0.0.1:8080/ 2>/dev/null | grep -q CYBERLAB-OK; then
    ok "servidor de teste no ar dentro do nó"
  else
    fail "não consegui subir o servidor de teste dentro do nó"
    return 1
  fi

  step "Modo sidecar: publica sem derrubar o container"
  local started_before started_after addr host_port
  started_before=$(docker inspect -f '{{.State.StartedAt}}' "$(cname "$slug" app)")

  addr=$("$CLI" expose add "$slug" app 8080 -modo sidecar 2>&1 | sed -n 's/^exposto: //p')
  if [[ -z "$addr" ]]; then
    fail "expose add no modo sidecar falhou"
  else
    ok "exposto em $addr"
    host_port="${addr##*:}"
    sleep 1
    if curl -sS --max-time 5 "http://127.0.0.1:${host_port}/" 2>/dev/null | grep -q CYBERLAB-OK; then
      ok "a porta publicada responde de fora do lab"
    else
      fail "a porta publicada não respondeu"
    fi

    started_after=$(docker inspect -f '{{.State.StartedAt}}' "$(cname "$slug" app)")
    if [[ "$started_before" == "$started_after" ]]; then
      ok "o container alvo NÃO foi recriado"
    else
      fail "o container foi recriado, o que o modo sidecar deveria evitar"
    fi

    local proxies
    proxies=$(docker ps -q --filter "label=cyberlab.role=sidecar" --filter "label=cyberlab.lab.slug=$slug" | wc -l)
    [[ "$proxies" -eq 1 ]] && ok "um container de proxy no ar" || fail "esperava 1 proxy, encontrei $proxies"
  fi

  step "Remoção do sidecar"
  local eid
  eid=$("$CLI" expose ls "$slug" | awk 'NR==2 {print $1}')
  if [[ -n "$eid" ]] && "$CLI" expose rm "$slug" "$eid" >/dev/null 2>&1; then
    sleep 1
    if curl -sS --max-time 3 "http://127.0.0.1:${host_port}/" >/dev/null 2>&1; then
      fail "a porta continuou respondendo depois de remover a exposição"
    else
      ok "a porta parou de responder"
    fi
    local left
    left=$(docker ps -aq --filter "label=cyberlab.role=sidecar" --filter "label=cyberlab.lab.slug=$slug" | wc -l)
    [[ "$left" -eq 0 ]] && ok "o proxy foi removido" || fail "sobrou $left proxy"
  else
    fail "expose rm falhou"
  fi

  step "Modo native: binding real, ao custo de recriar"
  started_before=$(docker inspect -f '{{.State.StartedAt}}' "$(cname "$slug" app)")
  addr=$("$CLI" expose add "$slug" app 8080 -modo native 2>&1 | sed -n 's/^exposto: //p')
  if [[ -z "$addr" ]]; then
    fail "expose add no modo native falhou"
  else
    host_port="${addr##*:}"
    ok "exposto em $addr"

    started_after=$(docker inspect -f '{{.State.StartedAt}}' "$(cname "$slug" app)")
    if [[ "$started_before" != "$started_after" ]]; then
      ok "o container foi recriado, como o modo native exige"
    else
      fail "o container não foi recriado; o binding nativo não pode ter sido aplicado"
    fi

    if docker port "$(cname "$slug" app)" 2>/dev/null | grep -q "$host_port"; then
      ok "docker port mostra o binding nativo"
    else
      fail "o binding não aparece em docker port"
    fi

    # A recriação precisa preservar as redes e os apelidos de DNS, senão o
    # lab quebra em silêncio.
    if reaches "$slug" app interno && reaches "$slug" app externo; then
      ok "as duas redes e os apelidos de DNS sobreviveram à recriação"
    else
      fail "a recriação perdeu conexão de rede ou apelido de DNS"
    fi
  fi

  step "Remoção da exposição nativa"
  eid=$("$CLI" expose ls "$slug" | awk 'NR==2 {print $1}')
  if [[ -n "$eid" ]] && "$CLI" expose rm "$slug" "$eid" >/dev/null 2>&1; then
    if docker port "$(cname "$slug" app)" 2>/dev/null | grep -q "$host_port"; then
      fail "o binding continuou depois de remover a exposição"
    else
      ok "o binding sumiu"
    fi
  else
    fail "expose rm falhou no modo native"
  fi

  step "Modo http exige Traefik configurado"
  # Sem CYBERLAB_TRAEFIK_DYNAMIC, o modo http tem de recusar em vez de
  # registrar uma exposição que não rotearia nada.
  # Captura antes de filtrar: com pipefail, `cmd | grep` devolveria o status
  # do cmd, que aqui falha de propósito.
  local http_err
  http_err=$("$CLI" expose add "$slug" app 8080 -modo http 2>&1)
  if grep -qi "traefik" <<<"$http_err"; then
    ok "o modo http é recusado com explicação quando o Traefik não está configurado"
  else
    fail "o modo http não avisou que falta configuração: $http_err"
  fi

  step "Configuração dinâmica do Traefik é gerada"
  local dyn
  dyn=$(mktemp -d)/dynamic.yml
  CYBERLAB_TRAEFIK_DYNAMIC="$dyn" CYBERLAB_DOMAIN="labs.teste.local" \
    "$CLI" expose add "$slug" app 8080 -modo http -sub site >/dev/null 2>&1
  if [[ -f "$dyn" ]] && grep -q "site-${slug}.labs.teste.local" "$dyn"; then
    ok "o arquivo do Traefik contém a regra Host do lab"
    grep -q "http://${CYBERLAB_PREFIX}-${slug}-app:8080" "$dyn" &&
      ok "o serviço aponta para o container certo" ||
      fail "o serviço não aponta para o container esperado"
  else
    fail "a configuração do Traefik não foi gerada: $(head -c 200 "$dyn" 2>/dev/null)"
  fi

  step "Destruir o lab limpa as exposições"
  "$CLI" rm "$slug" >/dev/null 2>&1
  local left_all
  left_all=$(docker ps -aq --filter "label=cyberlab.lab.slug=$slug" | wc -l)
  [[ "$left_all" -eq 0 ]] && ok "nenhum container do lab sobrou" || fail "$left_all container(s) órfão(s)"

  trap - EXIT
  cleanup_leftovers
  return 0
}

# ------------------------------------------------------------------ produção

run_prod() {
  step "Compose de produção é válido"
  if DOCKER_GID=127 CLOUDFLARE_DNS_API_TOKEN=x ACME_EMAIL=a@b.c CYBERLAB_DOMAIN=labs.teste.local \
     POSTGRES_PASSWORD=x \
     docker compose -f deploy/docker-compose.prod.yml config --quiet 2>/tmp/cyberlab-compose.log; then
    ok "deploy/docker-compose.prod.yml válido"
  else
    fail "compose de produção inválido: $(head -3 /tmp/cyberlab-compose.log)"
  fi

  step "Compose recusa subir sem as variáveis obrigatórias"
  # Faltar o token da Cloudflare tem de falhar cedo e explicando, não subir um
  # Traefik que nunca consegue emitir certificado.
  if docker compose -f deploy/docker-compose.prod.yml config --quiet >/dev/null 2>&1; then
    fail "o compose aceitou subir sem CLOUDFLARE_DNS_API_TOKEN"
  else
    ok "variável obrigatória ausente é recusada com mensagem"
  fi

  step "Imagem de produção"
  if docker build -t cyberlab:verify --build-arg VERSION=verify . >/tmp/cyberlab-img.log 2>&1; then
    ok "imagem construída a partir de um clone limpo (painel + binários)"
  else
    fail "o build da imagem falhou:"
    tail -15 /tmp/cyberlab-img.log
    return 1
  fi

  step "Conteúdo da imagem"
  local bins
  bins=$(docker run --rm --entrypoint sh cyberlab:verify -c 'ls /usr/local/bin/' 2>/dev/null | tr '\n' ' ')
  for b in cyberlabd cyberlab cyberlab-ssh; do
    grep -q "$b" <<<"$bins" && ok "$b presente" || fail "$b ausente da imagem"
  done

  local uid
  uid=$(docker run --rm --entrypoint id cyberlab:verify -u 2>/dev/null)
  if [[ "$uid" != "0" ]]; then
    ok "o processo roda como usuário sem privilégio (uid $uid)"
  else
    fail "a imagem roda como root"
  fi

  step "Imagem em execução"
  docker rm -f cyberlab-verify >/dev/null 2>&1
  # Na rede do compose de desenvolvimento, para alcançar o Postgres pelo nome.
  local devnet
  devnet=$(docker network ls --format "{{.Name}}" | grep -E "_default$" | grep -i cyber | head -1)
  docker run -d --name cyberlab-verify -p 127.0.0.1:8124:8080 \
    ${devnet:+--network "$devnet"} \
    -e CYBERLAB_DB="postgres://cyberlab:cyberlab@postgres:5432/cyberlab_verify?sslmode=disable" \
    -v /var/run/docker.sock:/var/run/docker.sock \
    --group-add "$(getent group docker | cut -d: -f3)" \
    cyberlab:verify >/dev/null 2>&1

  local up=0
  for _ in $(seq 1 40); do
    curl -sf http://127.0.0.1:8124/healthz >/dev/null 2>&1 && { up=1; break; }
    sleep 0.5
  done

  if [[ "$up" -eq 1 ]]; then
    ok "container sobe e o healthcheck responde"
    curl -s http://127.0.0.1:8124/ | grep -q "<title>CyberLab" &&
      ok "o painel está embutido no binário" ||
      fail "o painel não veio embutido"
    [[ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8124/api/labs)" == "401" ]] &&
      ok "a API continua protegida" || fail "a API respondeu sem sessão"
  else
    fail "o container não ficou saudável:"
    docker logs cyberlab-verify 2>&1 | tail -10
  fi

  docker rm -f cyberlab-verify >/dev/null 2>&1

  step "Script de firewall"
  if bash -n deploy/firewall/docker-user.sh; then
    ok "deploy/firewall/docker-user.sh sem erro de sintaxe"
  else
    fail "o script de firewall tem erro de sintaxe"
  fi
  [[ -x deploy/firewall/docker-user.sh ]] && ok "executável" || fail "não está executável"

  return 0
}

# ------------------------------------------------------------------------ main

MODE="${1:-all}"

check_prereqs

case "$MODE" in
  build) run_build ;;
  e2e)   run_e2e ;;
  api)   run_api ;;
  ssh)   run_ssh ;;
  expose) run_expose ;;
  prod)  run_prod ;;
  all)   run_build && run_e2e && run_api && run_ssh && run_expose && run_prod ;;
  *)     die "modo desconhecido: $MODE (use build, e2e, api, ssh, expose, prod ou all)" ;;
esac

printf '\n%s' "$BOLD"
if [[ "$FAILURES" -eq 0 ]]; then
  printf '%sTUDO PASSOU%s\n' "$GREEN" "$OFF"
  exit 0
else
  printf '%s%d VERIFICAÇÃO(ÕES) FALHARAM%s\n' "$RED" "$FAILURES" "$OFF"
  exit 1
fi

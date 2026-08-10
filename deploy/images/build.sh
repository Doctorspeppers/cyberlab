#!/usr/bin/env bash
# Builda uma imagem de lab, tagueia local + registry, e dá push.
#
# Uso: deploy/images/build.sh <nome> <tag> [build-args do docker build...]
#   deploy/images/build.sh atacante 1
#   deploy/images/build.sh atacante 1 --build-arg COM_METASPLOIT=false
#   deploy/images/build.sh aula-portas 1 --build-arg AULA_REF=v4
#
# CYBERLAB_REGISTRY define o host do registry (padrão: o desta instalação).
# Sem `docker login` feito antes, o push falha com 401 — veja deploy/DEPLOY.md,
# seção "MinIO e registry privado".
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "uso: $0 <nome> <tag> [build-args...]" >&2
  exit 1
fi

nome="$1"
tag="$2"
shift 2

registry="${CYBERLAB_REGISTRY:-registry.labs.pepper.dev.br}"
dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$nome"

if [ ! -d "$dir" ]; then
  echo "sem diretório de imagem em $dir" >&2
  exit 1
fi

local_tag="cyberlab/$nome:$tag"
registry_tag="$registry/cyberlab/$nome:$tag"

# A tag local continua existindo mesmo sem registry configurado — é ela que
# EnsureImage encontra primeiro, então nada quebra pra quem ainda não subiu
# o registry.
docker build "$@" -t "$local_tag" -t "$registry_tag" "$dir"
docker push "$registry_tag"

echo
echo "publicada: $registry_tag"
echo "se os templates ainda apontam pra $local_tag sem prefixo de registry, atualize-os."

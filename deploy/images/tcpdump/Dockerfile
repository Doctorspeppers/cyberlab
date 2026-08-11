# Imagem do sidecar de captura de tráfego (fase 7).
#
#   ./deploy/images/build.sh tcpdump 1
#
# Minúscula de propósito: este container só existe pelo tempo de uma captura,
# compartilhando o namespace de rede do nó-alvo (NetworkMode: container:<id>)
# e com CAP_NET_RAW só nele — nunca no cyberlabd. O comando de verdade é
# passado na criação do container (internal/capture), não pelo CMD daqui.

FROM alpine:3.22

RUN apk add --no-cache tcpdump && mkdir /capture

CMD ["tcpdump", "--version"]

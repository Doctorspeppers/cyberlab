# Problemas de deploy e como diagnosticá-los

Cada item aqui foi encontrado num deploy real, não imaginado. A ordem é a da
frequência com que enganam.

---

## O serviço responde no servidor e não responde para ninguém de fora

**O sintoma que engana:** `curl https://seu.dominio/` dentro do servidor devolve
`200`, os containers estão `healthy`, o certificado é válido, os logs não têm
erro — e o navegador de qualquer pessoa fica carregando até dar timeout.

**Por que engana tanto:** requisição feita de dentro do host passa pelo
`docker-proxy`, em espaço de usuário, e **não atravessa a cadeia FORWARD**. Só o
tráfego externo atravessa. Então toda verificação local passa enquanto o mundo
vê silêncio.

**Causa mais provável:** uma regra em `DOCKER-USER` filtrando por destino.
Depois do DNAT que publica a porta, o destino do pacote é o **IP do container**,
que é privado (as bridges do Docker vivem em `172.16/12`). Uma regra bem
intencionada como

```bash
iptables -I DOCKER-USER -d 172.16.0.0/12 -j DROP   # ERRADO
```

casa com o tráfego de **entrada** e mata toda conexão nova. As já estabelecidas
continuam funcionando pela regra de conntrack, o que faz o problema parecer
intermitente — uma aba aberta segue viva, uma aba nova não abre.

**Como confirmar em 20 segundos**, enquanto alguém tenta acessar:

```bash
tcpdump -i any -nn "tcp port 443 and tcp[tcpflags] & tcp-syn != 0" -c 10
```

SYN chegando e nenhum SYN-ACK saindo é o veredito: o pacote entra e o kernel o
descarta. Se nem o SYN aparecer, o problema está antes do servidor — provedor,
roteador ou DNS.

**Correção:** filtre por interface, não só por destino. As regras precisam ver
apenas tráfego que o container originou:

```bash
iptables -I DOCKER-USER -i br-+ -o eth0 -d 172.16.0.0/12 -j DROP   # certo
```

É o que `deploy/firewall/docker-user.sh apply` faz, descobrindo a interface de
saída pela tabela de rotas. Depois de aplicar, rode `docker-user.sh test`: ele
confirma as duas propriedades que precisam coexistir — o container **não**
alcança rede privada nem metadados, e **continua** alcançando a internet. Uma
regra ampla demais passa em qualquer inspeção visual.

---

## Terminal e topologia ao vivo não conectam

**Sintoma:** o painel carrega e a API responde, mas o console do navegador
mostra `Firefox não conseguiu estabelecer uma conexão com wss://.../api/events`.
Nada aparece nos logs do backend — a requisição nunca chega lá.

**Causa:** com HTTP/2 negociado, os navegadores tentam abrir WebSocket pelo
CONNECT estendido do [RFC 8441](https://bugzilla.mozilla.org/show_bug.cgi?id=1774572),
que o Traefik não implementa ([traefik#7853](https://github.com/traefik/traefik/issues/7853),
[mattermost#30285](https://github.com/mattermost/mattermost/issues/30285)). A
conexão morre no proxy.

**Como confirmar:** no HAR do navegador, a entrada do WebSocket aparece com
`"status": 0` e `httpVersion` vazio, enquanto todo o resto mostra `HTTP/2`.

**Correção:** `CYBERLAB_FORCE_HTTP1=true` no `.env`. Os roteadores passam a
anunciar apenas `http/1.1` no ALPN e o upgrade volta a funcionar. Verifique com

```bash
curl -s -i -b cookies.txt \
  -H "Connection: Upgrade" -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
  https://seu.dominio/api/events | head -1
```

Esperado: `HTTP/1.1 101 Switching Protocols`.

O custo é perder multiplexação h2 no painel — irrelevante para uma aplicação de
dois arquivos estáticos e chamadas JSON pequenas.

**HTTP/3 não resolve:** WebSocket sobre h3 depende do RFC 9220, ainda menos
implementado, e QUIC usa UDP/443, que muitos provedores filtram.

---

## O bastion SSH não responde de fora

**Causa comum:** o provedor filtra portas alternativas. Neste deploy, `2222`,
`8080`, `8443` e `29999` eram bloqueadas enquanto `22`, `80`, `443` e a faixa
`30000–31000` passavam — sem nenhuma regra no servidor.

**Como mapear** o que o provedor deixa entrar:

```bash
# no servidor
for p in 2222 8443 30022 31000; do (nohup timeout 40 python3 -m http.server $p --bind 0.0.0.0 >/dev/null 2>&1 &); done

# de outra máquina
for p in 2222 8443 30022 31000; do
  timeout 8 bash -c "(exec 3<>/dev/tcp/SEU_IP/$p)" 2>/dev/null && echo "$p passa" || echo "$p bloqueada"
done
```

**Correção:** ajuste `CYBERLAB_SSH_PORT` no `.env` para uma porta que passe, e
`CYBERLAB_PORT_MIN`/`MAX` para uma faixa liberada, sem sobrepor a do bastion. O
painel lê esses valores de `/api/config` e monta os comandos com a porta certa —
não há nada fixo no código.

---

## `docker compose` reclama de variável ausente

```
required variable CLOUDFLARE_DNS_API_TOKEN is missing a value
```

O Compose procura o `.env` no diretório **do arquivo compose** — aqui, `deploy/`
—, não na raiz do projeto. Use `--env-file .env` em todos os comandos, como o
`DEPLOY.md` mostra.

---

## Traefik não emite o certificado

Se o log mostrar `unable to parse email address`, o e-mail chegou literalmente
como `${ACME_EMAIL}`: **o Traefik não interpola variáveis de ambiente no arquivo
de configuração estática**. Por isso o e-mail vai por flag no compose, que o
Compose interpola.

Se o log parar em `Testing certificate renew` e `acme.json` ficar em 0 bytes, o
Traefik ainda não tem nenhum roteador que precise de certificado — confira se o
`cyberlabd` conseguiu escrever a configuração dinâmica:

```bash
docker run --rm -v cyberlab_traefik-dynamic:/d alpine cat /d/cyberlab.yml
docker logs cyberlabd 2>&1 | grep -i traefik
```

`permission denied` ali significa que o volume nasceu do root e o `cyberlabd`
roda como uid 10001. O Dockerfile já cria `/etc/traefik/dynamic` com o dono
certo, de modo que o volume vazio herde a permissão — se o volume foi criado
antes dessa correção, remova-o e suba de novo:

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml down
docker volume rm cyberlab_traefik-dynamic
docker compose --env-file .env -f deploy/docker-compose.prod.yml up -d
```

---

## O painel responde 502

O Traefik encontrou a rota mas não alcançou o backend. Quase sempre é rede: os
dois precisam estar na mesma. Confirme com

```bash
docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}' traefik cyberlabd
docker exec traefik wget -qO- http://cyberlabd:8080/healthz
```

Sem declarar `networks`, um serviço cai na rede default do compose enquanto o
outro fica na `edge` — a rota existe e não chega a lugar nenhum.

---

## Containers ficam `unhealthy` para sempre

Vale checar se o healthcheck faz sentido para aquele processo. Dois casos reais
neste projeto: o do Traefik dependia do endpoint `ping`, que precisa estar
habilitado no `traefik.yml`; e o do bastion era o healthcheck HTTP herdado da
imagem, mas ele fala SSH, não HTTP. Container eternamente `unhealthy` treina
todo mundo a ignorar o sinal e esconde o problema seguinte.

---

## O cyberlabd não sobe e reclama do banco

Ele espera até 60 segundos o Postgres aceitar conexões antes de desistir, porque
num compose ele costuma chegar antes do banco. Se estourar esse prazo:

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml logs postgres | tail -20
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec postgres \
  psql -U cyberlab -d cyberlab -c "SELECT 1"
```

Erro de autenticação quase sempre é `POSTGRES_PASSWORD` trocada depois do volume
já existir: a senha só é aplicada na **primeira** subida, quando o volume é
criado. Trocar a variável depois não muda a senha do banco. Ou altere pelo
`psql` com `ALTER USER`, ou remova o volume e restaure do backup.

## Conferência rápida depois de qualquer mudança

```bash
# de dentro do servidor — prova pouca coisa sozinho, mas descarta o óbvio
curl -s -o /dev/null -w "%{http_code}\n" https://seu.dominio/

# de FORA, que é o que importa
curl -s -o /dev/null -w "%{http_code} http/%{http_version}\n" https://seu.dominio/

# isolamento dos labs continua de pé?
sudo ./deploy/firewall/docker-user.sh test
```

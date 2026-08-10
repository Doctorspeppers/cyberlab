# Deploy no VPS

Guia para colocar o CyberLab em produção. Leia a seção de segurança antes de
subir: os labs rodam containers **propositalmente vulneráveis** numa máquina
com IP público, e as duas ressalvas ali não são refinamento.

## 1. Pré-requisitos

- VPS com Docker Engine e o plugin compose.
- Domínio numa conta Cloudflare.
- Portas 80, 443 e 2222 alcançáveis de fora.

## 2. DNS

Dois registros, criados uma única vez:

| Tipo | Nome | Conteúdo | Proxy |
|---|---|---|---|
| A | `labs` | IP do VPS | laranja (proxied) |
| A | `*.labs` | IP do VPS | **cinza (DNS only)** |

O wildcard cobre todo lab que você subir depois — nenhum cenário novo toca em
DNS, então não há propagação para esperar no meio da aula.

Se for usar o bastion SSH pelo mesmo nome, o registro precisa ficar **cinza**.
O proxy da Cloudflare só passa HTTP e HTTPS; SSH exigiria o Spectrum, que é
pago.

## 3. Token da Cloudflare

Em *My Profile → API Tokens → Create Token*, use o modelo **Edit zone DNS** e
restrinja à zona do seu domínio. O escopo é `Zone:DNS:Edit` e nada além disso:
o token serve só para o desafio ACME DNS-01 que emite o certificado wildcard.

## 4. Configuração

```bash
git clone https://github.com/Doctorspeppers/cyberlab.git
cd cyberlab
cp .env.example .env
```

No `.env`, preencha:

```ini
CYBERLAB_DOMAIN=labs.seudominio.com
CLOUDFLARE_DNS_API_TOKEN=<o token do passo 3>
ACME_EMAIL=voce@seudominio.com
DOCKER_GID=<saída de: getent group docker | cut -d: -f3>
POSTGRES_PASSWORD=<uma senha forte, gerada agora>
TZ=America/Sao_Paulo

# Terminal no navegador e topologia ao vivo usam WebSocket, que não funciona
# quando o navegador negocia HTTP/2 com o Traefik. Deixe ligado.
CYBERLAB_FORCE_HTTP1=true
```

Se o seu provedor filtrar portas — vários filtram —, ajuste também:

```ini
CYBERLAB_SSH_PORT=2222        # porta pública do bastion
CYBERLAB_PORT_MIN=30000       # faixa para publicar serviços dos labs
CYBERLAB_PORT_MAX=32000
```

O painel lê esses valores de `/api/config` e monta os comandos SSH com a porta
certa. Como descobrir quais portas o provedor libera está no
[TROUBLESHOOTING.md](TROUBLESHOOTING.md).

## 5. MinIO e registry privado (opcional)

Fundação de armazenamento para autoria de cenários (fases 14-16) e um lugar
real para as imagens de lab viverem, em vez de só no `docker images` deste
host. Pule esta seção se não for usar nenhum dos dois agora — sem
`MINIO_ROOT_USER`/`PASSWORD` no `.env`, o `cyberlabd` sobe normalmente com
`/api/uploads` desligada, e sem `CYBERLAB_REGISTRY_DOMAIN` o registry não
ganha rota no Traefik (mas continua acessível de dentro do host).

No `.env`, preencha:

```ini
MINIO_ROOT_USER=cyberlab
MINIO_ROOT_PASSWORD=<uma senha forte, gerada agora>
REGISTRY_HTTP_SECRET=<gere com: openssl rand -hex 32>
CYBERLAB_REGISTRY_DOMAIN=registry.labs.seudominio.com
```

`registry.labs.seudominio.com` precisa cair sob o mesmo wildcard
`*.labs.seudominio.com` do passo 2 — nenhum DNS ou certificado novo é
necessário.

O registry exige credencial pra **qualquer** operação — inclusive pull, não
só push. Não existe modo "leitura livre, escrita autenticada" no htpasswd
puro do `registry:2`. Por isso são duas contas, não uma: a sua, pra
`docker login` na mão, e uma de serviço, pro próprio `cyberlabd` conseguir
baixar uma imagem que só exista no registry (`htpasswd` vem no pacote
`apache2-utils`):

```bash
sudo apt install -y apache2-utils
htpasswd -Bbn <seu-usuário> <sua-senha> > deploy/registry_htpasswd
htpasswd -Bbn cyberlabd <outra-senha, gerada agora> deploy/registry_htpasswd
```

Coloque a segunda credencial no `.env`:

```ini
CYBERLAB_REGISTRY_USER=cyberlabd
CYBERLAB_REGISTRY_PASSWORD=<a mesma senha usada no htpasswd acima>
```

O arquivo `registry_htpasswd` é lido pelo container do registry; não é
versionado (mesmo tratamento do `.env`).

Suba os serviços e crie os dois buckets uma única vez — o MinIO não os cria
sozinho:

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml up -d minio registry

docker run --rm --network cyberlab-internal \
  -e MC_HOST_local=http://${MINIO_ROOT_USER}:${MINIO_ROOT_PASSWORD}@minio:9000 \
  minio/mc mb --ignore-existing local/registry local/cyberlab
```

Teste o login e o push antes de seguir:

```bash
docker login registry.labs.seudominio.com   # usuário/senha do htpasswd acima
docker tag alpine:3.22 registry.labs.seudominio.com/teste:1
docker push registry.labs.seudominio.com/teste:1
```

Um push sem `docker login` deve ser recusado com `401 Unauthorized` — se não
for, o `REGISTRY_AUTH_HTPASSWD_PATH` não está apontando para o arquivo certo.

## 6. Subir

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml up -d --build
docker compose --env-file .env -f deploy/docker-compose.prod.yml logs -f traefik
```

O `--env-file .env` não é opcional: o Compose procura o `.env` no diretório do
arquivo compose — aqui, `deploy/` —, não na raiz do projeto. Sem ele, a subida
falha reclamando de variável ausente.

A primeira emissão de certificado leva um ou dois minutos. Quando o log do
Traefik parar de falar em ACME, `https://labs.seudominio.com` responde.

## 7. Vindo de uma instalação com SQLite

Se você já rodava a versão anterior, traga as contas antes de criar qualquer
usuário novo:

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec cyberlabd \
  cyberlab migrate-sqlite /data/cyberlab.db
```

Traz contas, chaves SSH e convites pendentes. Não traz labs: o estado deles vive
nas labels do Docker, e os que estiverem no ar são reconhecidos sozinhos. O
comando é idempotente — rodar de novo não duplica nada.

## 8. Primeiro instrutor

O primeiro instrutor não tem quem o convide, então é criado pela CLI dentro do
container:

```bash
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec cyberlabd \
  cyberlab user add voce@exemplo.com -papel instructor

docker compose --env-file .env -f deploy/docker-compose.prod.yml exec -T cyberlabd \
  cyberlab passwd voce@exemplo.com
```

Daí em diante, tudo pelo painel: os alunos entram por link de convite.

## 9. Firewall — leia antes de considerar seguro

**A publicação de porta do Docker usa DNAT e é avaliada antes do ufw.** Um
`ufw deny` numa porta de container não bloqueia nada; apenas parece bloquear.
Regras para tráfego de container têm de ir na cadeia `DOCKER-USER`.

```bash
sudo ./deploy/firewall/docker-user.sh apply
sudo ./deploy/firewall/docker-user.sh test    # confirma que isolou sem derrubar
```

O subcomando `test` não é opcional. Ele verifica as duas propriedades que
precisam coexistir: o container **não** alcança rede privada nem os metadados
da nuvem, e **continua** alcançando a internet. Uma regra ampla demais passa na
inspeção visual e só aparece quando alguém tenta acessar de fora.

Isso impede que um container de lab alcance faixas privadas, o próprio host e o
endpoint de metadados da nuvem. Sem essa regra, comprometer o DVWA do exercício
é o primeiro passo para comprometer o VPS.

**Não filtre só por destino.** Depois do DNAT que publica uma porta, o destino
do pacote é o IP do container — que é privado. Uma regra `-d 172.16.0.0/12 -j
DROP` casa com isso e mata toda conexão nova vinda de fora, enquanto as já
estabelecidas continuam pela regra de conntrack. O sintoma engana: o serviço
responde de dentro do host e some para o mundo. Por isso as regras do script
casam pela interface de entrada e de saída, e não apenas pelo destino.

No ufw, libere apenas o que é seu:

```bash
sudo ufw allow 22/tcp     # sua administração
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 2222/tcp   # bastion dos alunos
sudo ufw allow 30000:32000/tcp   # faixa das portas publicadas pelos labs
sudo ufw enable
```

## 10. Proteção do bastion

A porta 2222 fica exposta e recebe varredura constante. O bastion só aceita
chave pública — não há senha para adivinhar —, mas limitar a taxa evita o ruído
nos logs e o consumo à toa:

```bash
sudo apt install -y fail2ban
sudo tee /etc/fail2ban/jail.d/cyberlab.conf >/dev/null <<'EOF'
[cyberlab-ssh]
enabled  = true
port     = 2222
filter   = sshd
logpath  = /var/log/syslog
maxretry = 5
bantime  = 1h
EOF
sudo systemctl restart fail2ban
```

## 11. Backup

Dois volumes importam. O `acme.json` guarda o certificado; perdê-lo apenas
força uma reemissão, mas o Let's Encrypt tem limite de taxa, então vale
guardar.

O banco é PostgreSQL, então o backup é um dump — não dá para copiar arquivo com
o serviço no ar:

```bash
mkdir -p backup
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec -T postgres \
  pg_dump -U cyberlab cyberlab | gzip > backup/cyberlab-$(date +%F).sql.gz

docker run --rm -v cyberlab_traefik-acme:/acme:ro -v "$PWD/backup:/backup" \
  alpine tar czf /backup/acme-$(date +%F).tar.gz /acme
```

Restaurar é `gunzip -c ... | psql -U cyberlab cyberlab` num banco vazio. As
migrations não precisam rodar antes: o dump traz o schema.

## 12. Atualizar

```bash
git pull
docker compose --env-file .env -f deploy/docker-compose.prod.yml up -d --build
```

As migrations do banco são aplicadas sozinhas na subida. Os labs no ar
sobrevivem ao restart: o estado é reconstruído a partir das labels do Docker.

## Quando algo não funciona

[TROUBLESHOOTING.md](TROUBLESHOOTING.md) reúne os problemas encontrados em
deploy real, com o comando que confirma cada diagnóstico. O primeiro da lista —
serviço que responde no servidor e some para o mundo — é o que mais engana.

## Operação do dia a dia

```bash
# ver o que está no ar
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec cyberlabd cyberlab ls

# remover labs expirados agora, sem esperar o reaper
docker compose --env-file .env -f deploy/docker-compose.prod.yml exec cyberlabd cyberlab reap

# limpeza de emergência: tudo que a plataforma criou, e só isso
docker rm -f $(docker ps -aq -f label=cyberlab.managed=true)
```

## Dimensionamento

Cada nó de lab consome o que o template declarar. Com os cenários que
acompanham o projeto — três containers, 512 MB e meio núcleo por nó —, um VPS
de 4 GB atende com folga uma turma de dez alunos com um lab cada.

O reaper destrói labs após o TTL do template. Num servidor compartilhado isso
não é otimização: sem ele, labs esquecidos enchem a máquina em poucas semanas.

# Registro de decisões

Por que cada escolha foi feita e o que foi descartado no caminho. O objetivo é não reabrir discussão já fechada — e, quando reabrir, que seja com o argumento original à vista.

---

## Restrições que não são escolha

Três limitações reais do Docker e do Traefik moldaram boa parte da arquitetura. Não são contornáveis; o desenho foi feito em cima delas.

**A Engine API não altera `PortBindings` de container em execução.** `POST /containers/{id}/update` só muda limites de recurso e restart policy. Publicar uma porta nova exige recriar o container ou colocar um proxy na frente. É a origem do modo híbrido de exposição.

**O Traefik não roteia SSH por hostname.** Roteamento TCP depende de `HostSNI`, que exige TLS na conexão, e SSH puro não tem SNI. É a origem do bastion próprio, que resolve o destino pelo *username* em vez do hostname.

**`docker network connect/disconnect` funciona em container rodando.** O único dos três que joga a favor — e por sorte é justamente o gesto didático mais valioso: segmentação, pivoting e isolamento de um host comprometido, demonstrados ao vivo.

---

## Acesso SSH: bastion próprio

**Decidido:** um servidor SSH nosso em Go, na porta 2222, que autentica o aluno e faz `docker exec` no container alvo.

Ganho central: **nenhuma imagem de lab precisa de `sshd` instalado**. O bastion não fala SSH com o container — ele termina a conexão do aluno e usa `ContainerExecAttach`. Qualquer imagem funciona, até `alpine` puro. Como bônus, a autorização fica centralizada e as sessões podem ser gravadas para revisão depois da aula.

**Descartado — uma porta de host por container.** Exigiria `sshd` em toda imagem, uma faixa larga de portas aberta no firewall, e a porta mudaria a cada recriação do container.

**Descartado — TCP + TLS via Traefik com `HostSNI`.** Funciona no papel e daria hostname por nó, mas obrigaria cada aluno a usar `stunnel` ou `openssl s_client` no cliente. Elegante na arquitetura, ruim na sala de aula.

**Descartado — Cloudflare Tunnel.** Muito seguro, nada exposto direto na internet, mas cada aluno precisaria instalar e configurar o `cloudflared`, e amarraria o lab à conta Cloudflare.

---

## Porta do bastion: 2222, não 22

**Decidido:** o bastion escuta em 2222 dentro do container, publicado como `2222:2222`. O `sshd` do host fica intocado na porta 22.

Risco de lockout é zero, e não precisa de root nem de `CAP_NET_BIND_SERVICE`. O custo é o aluno ver a flag `-p 2222` — resolvido pelo bloco `~/.ssh/config` que o painel gera pronto, deixando o comando final como `ssh lab-a1b2c3-kali`.

**Descartado por ora — tomar a porta 22 do host.** Daria o comando mais limpo, mas exige migrar o `sshd` do host para outra porta. No Ubuntu 24.04 o SSH é ativado por socket, então mudar `Port` no `sshd_config` **não tem efeito nenhum** — é preciso mexer no `ssh.socket`, mantendo as duas portas ativas até validar numa sessão paralela. Fica disponível como migração futura: é só mudar a publicação, sem retrabalho.

**Não aplicável neste servidor — segundo IP dedicado.** Seria a solução ideal (host e bastion cada um com sua porta 22), mas depende de um IPv4 extra ou IPv6 no VPS.

---

## DNS: wildcard + DNS-01

**Decidido:** um registro A wildcard `*.labs.dominio.com` apontando para o servidor, criado uma única vez à mão. O token Cloudflare serve apenas para o desafio ACME DNS-01 do Traefik emitir o certificado wildcard.

Subir um lab novo não toca em DNS: propagação zero, e o escopo do token fica no mínimo — só `Zone:DNS:Edit` na zona usada.

**Descartado — registro por lab via API da Cloudflare.** Permitiria proxy laranja e regras por lab, ao custo de latência de propagação na criação, limpeza de registros órfãos e um token com permissão de escrita usada de verdade em runtime.

**Nota sobre o bastion:** seu registro DNS precisa ficar cinza (DNS only). O proxy laranja só passa HTTP e HTTPS; SSH exigiria o Spectrum, que é pago.

---

## Traefik sem o socket Docker

**Decidido:** o Traefik recebe configuração dinâmica por *file provider*. O backend escreve o arquivo, o Traefik faz watch.

O socket Docker equivale a root no host. Apenas o `cyberlabd` o monta. Além de eliminar a superfície de ataque mais óbvia, as regras de roteamento ficam auditáveis e sob controle total do backend.

**Descartado — Docker provider com labels.** É o caminho idiomático do Traefik, mas exigiria dar o socket ao proxy (ou manter um socket-proxy adicional na frente) sem ganho compensatório aqui.

---

## Isolamento: uma rede de borda por lab

**Decidido:** quando um lab expõe HTTP, o Traefik é conectado à rede de borda **daquele lab**. O mesmo vale para a rede de egress: uma por lab.

**Descartado — rede de borda compartilhada entre todos os labs.** Seria mais simples de operar e manteria o Traefik com uma rede só, mas criaria caminho lateral entre labs de alunos diferentes. Num ambiente cujo propósito é ensinar pivoting, esse vazamento não é aceitável.

---

## Exposição de portas: híbrido

**Decidido:** três modos, escolhidos por porta.

- **HTTP via Traefik** é o caminho principal: nenhuma porta de host consumida, TLS de graça pelo wildcard, endereço legível (`dvwa-a1b2c3.labs.dominio.com`).
- **Sidecar `socat`** é o padrão para TCP arbitrária: instantâneo, não derruba o alvo, e remover a exposição é só matar o sidecar. Ressalva a comunicar em aula — o alvo vê o tráfego com o IP do proxy, então exercício de análise de origem pede o outro modo.
- **Recriar o container** entrega binding nativo real, preservando volumes, labels e conexões de rede, ao custo de perder estado em memória e processos rodando.

Oferecer os dois últimos em vez de escolher um tem valor didático próprio: dá para mostrar a diferença entre um proxy e um binding real usando o mesmo ambiente.

---

## Estado: labels do Docker como fonte da verdade

**Decidido:** todo objeto criado carrega labels `cyberlab.*` (lab, owner, template, nó, papel). O Postgres guarda apenas o que não cabe em label — usuários, quotas, sessões, histórico.

Assim o backend se recupera sozinho após restart, reconstruindo o estado inteiro a partir do Docker, e a limpeza de emergência é um comando só. Um reconciler compara Docker e banco periodicamente; o stream `client.Events()` alimenta a topologia ao vivo, sem polling.

---

## Identidade e permissões

**Decidido:** contas locais com convite por link. O aluno define a senha e cadastra a chave pública SSH no perfil — a mesma identidade serve para o painel e para o bastion.

Sem dependência externa, funciona em rede isolada. **Descartado — OAuth GitHub/Google**, que exigiria internet no login e uma app registrada.

**Decidido:** o aluno sobe e destrói labs do catálogo por conta própria, sujeito a quota (labs ativos, CPU, memória, TTL), e tem controle total dentro do próprio lab. O instrutor vê e controla tudo.

Autonomia reduz o gargalo de o instrutor provisionar tudo à mão, e a quota mais o reaper por TTL protegem o VPS — sem o reaper, a máquina enche em duas semanas.

---

## Stack

**Go no backend** pelo SDK oficial do Docker e por compilar num binário único, fácil de levar para qualquer servidor. `jackc/pgx/v5`, driver puro em Go para o Postgres, mantém o binário estático de verdade — sem depender de cgo.

**Vite + React + TanStack + shadcn/ui no frontend**, escolha do próprio projeto. `@xyflow/react` para a topologia, porque suporta arrastar um nó para dentro de uma rede — o gesto que dispara o `network connect`. `@xterm/xterm` para o terminal.

**Um único caminho de código** (`internal/execstream`) atende terminal web e bastion SSH, o que garante que a checagem de autorização é literalmente a mesma nos dois.

---

## Publicação

**Decidido:** o código é público, sob licença MIT. O que continua fora do repositório é o material do instrutor: os roteiros de aula (`templates/*.roteiro.md`, ignorados pelo git e servidos pelo painel só para instrutores) e o planejamento interno. Cenário público com roteiro público entrega as respostas do exercício.

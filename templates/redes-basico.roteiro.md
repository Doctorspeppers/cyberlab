# DEMONSTRAÇÃO DE ABERTURA — Redes básicas

**Duração:** 20 min · **Pré-requisito:** nenhum — é o próprio pontapé do curso · **Cenário:** `redes-basico`

Este não é uma "AULA" como as outras — é a demonstração que abre o curso,
antes mesmo da AULA Portas. O cenário existe para dois motivos ao mesmo
tempo: os três nós são `alpine:3.22` puro, sem imagem customizada nem
download pesado, então sobe em segundos — o que o torna o teste de fumaça da
própria plataforma — e para 20 minutos de demonstração ao vivo, no projetor,
antes de qualquer aluno tocar num teclado.

> **Antes de começar:** suba você mesmo o lab `redes-basico` uma vez antes da
> aula e confirme os comandos abaixo — a imagem é só `alpine`, então não tem
> `descobrir`/`escutar`/`conectar` aqui, só o `ip` e o `ping` que já vêm no
> sistema. As mensagens de erro do `ping` do Alpine (`busybox`) são
> ligeiramente diferentes das que a turma vai ver depois na AULA Portas e na
> AULA Segmentação (que usam uma imagem baseada em Ubuntu) — não é
> inconsistência do curso, é diferença real entre implementações de `ping`,
> e vale mencionar isso de passagem se alguém notar.

**A ideia que a demonstração precisa deixar plantada, em 20 minutos:** dá
para desenhar uma rede com uma fronteira de verdade, subir do zero, e
derrubar essa fronteira ao vivo, na frente da turma — antes deles saberem
nem o nome de nenhum dos comandos envolvidos. É a promessa do curso inteiro,
resumida numa demonstração.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:05 | Abertura e teste de fumaça | Subir o lab na frente da turma, e ele já estar pronto |
| 0:05 – 0:12 | Duas redes, três máquinas | `app` fala com os dois lados; os outros dois, não |
| 0:12 – 0:18 | A quebra ao vivo | Conectar e desconectar pelo painel |
| 0:18 – 0:20 | Fechamento | O gancho para a AULA Portas |

---

## 0:00 – 0:05 · Abertura e teste de fumaça

**Objetivo:** a primeira impressão da plataforma — rápida, e sem enrolação.

> "Antes de qualquer coisa, uma prova rápida: eu vou pedir para a
> plataforma me dar um laboratório inteiro, com três máquinas e duas redes,
> e cronometrar quanto tempo leva."

Suba o lab `redes-basico` no painel, no projetor. Como os três nós usam
`alpine` puro (sem download de imagem grande), o lab costuma ficar pronto em
poucos segundos.

> "Isso que vocês acabaram de ver — três máquinas de verdade, cada uma um
> container isolado, prontas em segundos — é o que vocês vão usar em toda
> aula daqui para frente. Ninguém vai instalar nada na própria máquina."

---

## 0:05 – 0:12 · Duas redes, três máquinas

**Objetivo:** mostrar a fronteira antes de nomear qualquer conceito.

Abra o terminal do nó `externo`:

```bash
ip addr
```

**O que aparece:** um endereço só, em `10.20.1.0/24`.

```bash
ping -c 2 10.20.1.3
```

(o IP do `app`, mostrado no painel) — responde normalmente. Agora, sem
explicar por quê, tente o IP do `interno` (algo em `10.20.2.x`):

```bash
ping -c 2 10.20.2.3
```

**O que acontece:** `ping: sendto: Network unreachable` — na hora, sem
demora nenhuma.

> "Reparem: nem tentou de verdade. É a mesma coisa que vocês vão explorar a
> fundo daqui a duas semanas, na AULA Segmentação — hoje é só para vocês
> **verem** que existe, uma vez, antes de saberem o nome disso."

Abra o terminal do `app` e mostre a diferença:

```bash
ip addr
```

**O que aparece:** **dois** endereços — um em cada rede. Ping para os dois
lados funciona, dos dois lados. `app` é o único que enxerga tudo.

---

## 0:12 – 0:18 · A quebra ao vivo

**Objetivo:** o momento de maior impacto visual da demonstração — a
fronteira caindo, sem ninguém mexer em código nenhum.

No terminal do `externo`, um laço que insiste (um `ping` comum encerraria
na hora com `Network unreachable`, e não sobraria nada rodando para a turma
ver mudar):

```bash
while true; do
  if ping -c1 -W1 10.20.2.3 >/dev/null 2>&1; then
    echo "interno RESPONDE"
  else
    echo "interno inalcançável"
  fi
  sleep 1
done
```

Deixe rodando, cuspindo `interno inalcançável`. **Sem parar o laço**, no
painel, arraste o `externo` para dentro da rede `privada`.

**O que acontece:** em um ou dois segundos, as linhas viram `interno
RESPONDE`, na frente de todo mundo — sem reiniciar nenhum container.

> "Ninguém explorou vulnerabilidade nenhuma. Ninguém digitou senha. Alguém
> só ligou uma máquina numa rede onde ela não devia estar — e o resultado
> foi instantâneo. É basicamente todo o assunto da AULA Segmentação, numa
> demonstração de trinta segundos."

Desconecte no painel e mostre as linhas voltando a `interno inalcançável`.

---

## 0:18 – 0:20 · Fechamento

> "O que vocês acabaram de ver — subir um cenário em segundos, e uma
> fronteira de rede caindo e voltando ao vivo — é a plataforma que vocês vão
> usar até o fim do curso. A primeira aula de verdade é sobre algo mais
> simples que fronteira: é sobre **conversar** com o colega do lado, e
> começa já já."

---

## Apoio ao instrutor

### Comandos de bolso

```bash
ip addr                     # em que rede(s) estou?
ping -c 2 IP                # o host responde?
ping -c1 -W1 IP              # ping com timeout curto, para o laço de demonstração
```

### O cenário

Rede `publica` (`10.20.1.0/24`): `externo` e `app`. Rede `privada`
(`10.20.2.0/24`): `app` e `interno`. `app` é o único host com um pé em cada
rede. Todos os nós usam `alpine:3.22` sem customização — daí a velocidade de
provisionamento. Os IPs finais mudam a cada lab; confirme no painel antes de
ditar qualquer endereço.

### Se der errado

**"O ping para dentro da rede privada não falha na hora, demora."** Confira
se por acaso alguém (você, num teste anterior) já conectou `externo` à rede
`privada` — nesse caso o teste passa de verdade, e a demonstração perde o
efeito. Destrua e suba o lab de novo.

**"A mensagem de erro do `ping` é diferente da que está escrita aqui."**
Confirme a versão da imagem `alpine` — mensagens de erro de rede do
`busybox` mudam ligeiramente entre versões. O conceito (recusa instantânea,
sem tentativa) importa mais que o texto exato.

### O que costuma dar errado na condução

- **Tentar explicar rota, sub-rede e `ip route` nesta demonstração.** Não é
  o momento — isso é o miolo da AULA Segmentação, duas semanas depois. Aqui
  o objetivo é só impressionar e dar gancho, em 20 minutos.
- **Deixar a demonstração passar de 20 minutos.** É abertura de curso, não
  aula. Se a turma começar a fazer perguntas de fundo, anote e prometa
  responder "na aula que é sobre isso".

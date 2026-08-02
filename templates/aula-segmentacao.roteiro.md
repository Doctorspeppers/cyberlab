# AULA — Segmentação de rede

**Duração:** 1h30 · **Pré-requisito:** AULA Portas · **Cenário:** `aula-segmentacao`

Continuação direta da aula de portas. Lá a turma viveu uma rede onde *todos
enxergavam todos*. Esta aula parte exatamente daí: e quando não deveriam?

> **Antes de começar:** suba o seu próprio lab e deixe o painel aberto no
> projetor. Cada aluno tem a própria cópia — ninguém interfere no ambiente do
> outro, e é por isso que dá para todo mundo experimentar conectar e
> desconectar sem virar bagunça.

**A ideia que a aula precisa deixar plantada:** falha de segmentação não é
exploit exótico. É uma conexão de rede no lugar errado.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:10 | Abertura | Retomada da aula passada e a pergunta que move esta |
| 0:10 – 0:25 | Reconhecimento | `descobrir` no visitante e a lista que encolheu |
| 0:25 – 0:45 | A fronteira | Provar o que existe, o que não responde, e por quê |
| 0:45 – 0:50 | Pausa | — |
| 0:50 – 1:05 | O host de dois pés | `app`, a ponte, e o fonte do `descobrir` |
| 1:05 – 1:20 | A quebra ao vivo | Conectar o visitante à rede privada, e desfazer |
| 1:20 – 1:30 | Fechamento | Nomear os conceitos e o gancho para a próxima |

---

## 0:00 – 0:10 · Abertura

**Objetivo:** ligar o que eles já sentiram ao tema de hoje, sem introduzir
conceito novo ainda.

Comece pela memória da aula passada, não pela definição:

> "Semana passada vocês rodaram `descobrir` e apareceu a turma inteira. Todo
> mundo conseguiu conectar em todo mundo. Isso foi bom para aprender — mas
> pensem numa empresa. Faz sentido que o notebook da recepção alcance o
> servidor de folha de pagamento?"

Deixe eles responderem. Alguém vai dizer "não". Aí:

> "Então hoje a gente vai olhar uma rede onde existe uma fronteira. E a
> primeira tarefa de vocês é **achar** essa fronteira — porque ela não aparece
> em lugar nenhum. Não tem placa."

Peça que subam o lab `aula-segmentacao` e abram o terminal do nó `visitante`.

> **Nota:** não descreva a topologia agora. Se você contar que existem duas
> redes e três máquinas, o bloco seguinte vira confirmação em vez de
> descoberta. Deixe o mapa do painel para o final do bloco 2.

---

## 0:10 – 0:25 · Reconhecimento

**Objetivo:** repetir o gesto da aula passada e receber um resultado diferente.

Todos no terminal do `visitante`:

```bash
descobrir
```

**O que aparece:** três endereços.

```
IP             NOME
10.30.1.1      (sem nome)
10.30.1.2      visitante        <- você
10.30.1.3      cl-SLUG-app
```

Duas perguntas, nesta ordem:

**"Quem é o `10.30.1.1`, que não tem nome?"** É o roteador da rede — o ponto de
saída. Toda rede tem um, e ele não é um colega de vocês. Vale marcar: nem tudo
que responde a um ping é uma máquina de gente.

**"Quantas máquinas vocês acham que existem neste lab?"** Deixe o palpite no ar.

Agora o teste que eles já sabem fazer. Peça que confirmem que o `app` está vivo
de verdade:

```bash
ping -c 3 10.30.1.3
```

Funciona. Então a rede funciona e o `descobrir` funciona. A lista é curta
porque a rede é pequena — não porque a ferramenta falhou.

Só **agora** abra o painel no projetor e mostre a topologia: três máquinas,
duas redes. O `banco` existe, está rodando, e o visitante não o viu.

> **Nota:** este é o momento de maior valor da aula. Eles procuraram, acharam
> menos do que existe, e agora veem o que estava escondido. Não apresse.

---

## 0:25 – 0:45 · A fronteira

**Objetivo:** sair de "não apareceu" para "existe e não tem como chegar", que
são coisas diferentes.

No painel, mostre o IP do `banco` (algo em `10.30.2.x`). Peça que tentem, do
`visitante`:

```bash
ping -c 3 10.30.2.3
```

**O que acontece:**

```
ping: connect: Network is unreachable
```

E note: **na hora**. Não teve espera, não teve timeout. O comando nem chegou a
mandar um pacote.

Aqui está a pergunta que separa quem entendeu de quem decorou:

> "De onde veio essa mensagem? Quem respondeu isso — o banco?"

A resposta é não, e é o ponto central do bloco. **Essa mensagem veio do próprio
sistema do visitante.** Ele olhou a tabela de rotas, não achou nenhum caminho
que levasse a `10.30.2.x` e desistiu antes de gerar o pacote. O banco nunca
soube que alguém tentou.

Prove no terminal:

```bash
ip route
```

**O que aparece:** uma linha só.

```
10.30.1.0/24 dev eth0 proto kernel scope link src 10.30.1.2
```

Traduza para a turma: *"eu sei chegar em `10.30.1.x`, pela minha interface
`eth0`. Sobre qualquer outro endereço, eu não sei nada."* Não existe rota
padrão — não existe "se não for daqui, manda para o roteador".

Confirme com o `ip addr`: o visitante tem **um** endereço, numa rede só.

Feche com o nmap, que reforça o mesmo:

```bash
nmap -sn 10.30.2.0/24
```

**O que acontece:** falha instantânea, repetindo `failed to determine route`
para cada alvo, e termina com `0 hosts scanned`. O nmap é uma ferramenta séria
e nem tentou — pelo mesmo motivo.

Escreva no quadro, com as palavras deles, e compare com a aula passada:

| Aula de portas | Hoje |
|---|---|
| `connection refused` | `Network is unreachable` |
| chegou lá e o host disse "não" | não saiu daqui |
| quem respondeu foi **o outro** | quem respondeu foi **o seu próprio sistema** |
| **a porta** estava fechada | **o caminho** não existe |

> **Nota:** se alguém perguntar "e se o banco estivesse desligado?" — excelente
> pergunta, guarde para o fim. Da rede pública é impossível distinguir: as duas
> situações dariam erro. Só de dentro da rede privada dá para saber. Isso *é* a
> segurança que a segmentação oferece.

---

## 0:45 – 0:50 · Pausa

---

## 0:50 – 1:05 · O host de dois pés

**Objetivo:** descobrir que existe uma máquina nas duas redes, e que ela é o
ponto mais valioso do cenário.

Peça que abram o terminal do `app` — outro nó do mesmo lab deles.

```bash
ip addr
ip route
```

**O que aparece:** **dois** endereços, um em cada faixa, e **duas** rotas. O
`app` está nas duas redes ao mesmo tempo.

Teste os dois lados:

```bash
ping -c 2 10.30.1.2        # o visitante
ping -c 2 10.30.2.3        # o banco
```

Os dois respondem. O `app` fala com todo mundo; ninguém mais fala com todo
mundo.

Agora o momento que a imagem da aula foi feita para permitir. Rode, no `app`:

```bash
descobrir
```

**O que acontece:** ele varre `10.30.1.0/24` — a rede pública. Um lado só. O
`banco` não aparece, mesmo o `app` alcançando o banco sem problema nenhum.

Pergunte por quê, e mande ler o fonte:

```bash
less /opt/aula/bin/descobrir
```

A resposta está nas primeiras linhas: o script pega o **primeiro** endereço da
máquina (`head -1`) e varre a faixa dele. Numa máquina com um pé em cada rede,
"o primeiro" é uma escolha arbitrária — e metade da rede fica invisível.

Corrija à mão, e agora funciona:

```bash
nmap -sn 10.30.2.0/24
```

> **Nota:** esta é a lição mais transferível do dia, e não é sobre redes: a
> ferramenta respondeu com precisão a uma pergunta que não era a que você
> achava que estava fazendo. Quem não lê o que a ferramenta faz confia num
> resultado incompleto sem saber que está incompleto.

Feche o bloco com a pergunta certa:

> "Se vocês fossem invadir esta rede, qual das três máquinas atacariam?"

A resposta é o `app`, e o motivo é que ele é o único caminho. Guarde isso —
é a aula da semana que vem.

---

## 1:05 – 1:20 · A quebra ao vivo

**Objetivo:** ver a segmentação cair e voltar, e entender que é uma ação banal
que faz isso.

Primeiro **você**, no projetor, no seu lab.

Um `ping` comum não serve aqui: com `Network is unreachable` ele **encerra na
hora**, e não sobra nada rodando para a turma ver mudar. Use um laço, que
insiste e mostra a virada:

```bash
while true; do
  if ping -c1 -W1 10.30.2.3 >/dev/null 2>&1; then
    echo "$(date +%T)  banco RESPONDE"
  else
    echo "$(date +%T)  banco inalcançável"
  fi
  sleep 1
done
```

Deixe rolando, cuspindo `banco inalcançável` a cada segundo. **Sem parar o
laço**, vá ao painel e arraste o `visitante` para dentro da rede `privada`.

**O que acontece:** em um ou dois segundos as linhas viram `banco RESPONDE`, na
frente de todo mundo. O container não reiniciou. Ninguém tocou no `banco`.

Deixe assentar e desfaça: selecione a ligação no painel e desconecte. As linhas
voltam a `banco inalcançável`.

> **Nota:** o efeito depende do laço estar rodando **antes** de você conectar.
> Se você conectar primeiro e testar depois, vira só mais um comando que
> funciona. O que ensina é a transição acontecendo ao vivo.

Agora eles, cada um no próprio lab:

1. Deixe o laço acima rodando no `visitante`.
2. No painel, conecte o `visitante` à rede `privada`.
3. Confirme que virou `banco RESPONDE`.
4. Noutro terminal, rode `ip addr` e `ip route`: apareceu uma interface nova
   (`eth1`, em `10.30.2.x`) e uma rota nova. **É a rota que mudou tudo.**
5. Rode `descobrir`. O banco aparece?
6. Desconecte e confirme que voltou a falhar.

> **Se travar no passo 5:** o `descobrir` continua varrendo `10.30.1.0/24`,
> pelo motivo do bloco anterior — a interface nova é a segunda, e ele só olha a
> primeira. É uma decepção útil: mostra que o aluno reconheceu o comportamento
> em vez de decorar. Peça `nmap -sn 10.30.2.0/24`, que agora acha o banco.

Fechamento do bloco, dito com todas as letras:

> "Ninguém explorou vulnerabilidade nenhuma. Ninguém achou senha. Alguém só
> ligou uma máquina numa rede onde ela não devia estar. É assim que a maioria
> dos incidentes reais de segmentação acontece — configuração, não ataque."

---

## 1:20 – 1:30 · Fechamento

**Objetivo:** nomear o que eles fizeram, para virar vocabulário utilizável.

Agora, e só agora, os termos:

- **Segmentação** — dividir a rede para que uma parte não alcance a outra.
- **Rota** — a linha da tabela que diz "para chegar nesta faixa, saia por aqui".
  Sem rota não há caminho, e o pacote nem nasce.
- **Host de dois pés (*dual-homed*)** — máquina em duas redes ao mesmo tempo. É
  ponte, e é por isso que é alvo.
- **Segmento isolado** — a rede que só deveria ser alcançável de dentro, onde
  moram banco de dados e serviços internos.
- **Superfície de ataque** — daqui, o que eu consigo alcançar? A resposta muda
  conforme onde você está. Foi o que eles mediram na prática hoje.

Três perguntas de verificação, respondidas em voz alta pela turma:

1. Qual a diferença entre `connection refused` e `Network is unreachable` —
   e quem emite cada uma?
2. Por que o `app` é o alvo mais valioso deste cenário?
3. O que exatamente mudou quando conectamos o visitante à rede privada?

**Gancho para a próxima aula:**

> "Vocês descobriram que o `app` é a ponte. Na próxima aula a gente não vai ter
> painel para arrastar nada: vocês vão entrar no `app` e usar ele para alcançar
> o banco, do jeito que um atacante faria. Isso tem nome — chama-se
> **pivoting**."

---

## Apoio ao instrutor

### Comandos de bolso

```bash
descobrir                   # varre a faixa da PRIMEIRA interface
ping -c 3 IP                # o host responde?
ip addr                     # em que redes eu estou?
ip route                    # por onde saem meus pacotes? (a prova da fronteira)
nmap -sn 10.30.2.0/24       # varrer uma faixa específica
tcpdump -n -i any icmp      # ver os pacotes de ping passando
```

### Faixas do cenário

| Rede | Faixa | Quem mora nela |
|---|---|---|
| `publica` | `10.30.1.0/24` | `visitante`, `app` |
| `privada` | `10.30.2.0/24` | `app`, `banco` |

Os IPs finais mudam a cada lab; `.1` é sempre o roteador da rede. Confirme no
painel antes de ditar qualquer endereço para a turma.

### Saídas exatas, para você reconhecer de relance

| Comando | Onde | Resultado |
|---|---|---|
| `descobrir` | `visitante` | 3 endereços: roteador, ele mesmo, `app` |
| `ping 10.30.2.x` | `visitante` | `connect: Network is unreachable`, imediato |
| `ip route` | `visitante` | uma linha só, sem rota padrão |
| `nmap -sn 10.30.2.0/24` | `visitante` | `failed to determine route`, 0 hosts |
| `ip addr` | `app` | dois endereços, um em cada faixa |
| `descobrir` | `app` | varre só `10.30.1.0/24` |

### Se der errado

**"Não aparece ninguém no `descobrir`."** Confirme que os três nós estão
rodando no painel. Se um estiver parado, o `descobrir` acha só a si mesmo e o
roteador.

**"O ping para o banco responde antes da hora."** Alguém já conectou o
visitante à rede privada — o lab é dele, então é legítimo. Peça para
desconectar no painel e recomeçar.

**"`descobrir` demora muito."** Ele varre 254 endereços. Numa rede vazia leva
alguns segundos; se passar de um minuto, o nó está sem recursos — destrua e
suba o lab de novo.

**Ninguém alcança a internet, e isso é de propósito.** As duas redes são
isoladas: não tente instalar pacote durante a aula. Tudo que a aula precisa já
está na imagem.

### O que costuma dar errado na condução

- **Contar a topologia cedo demais.** Mata o bloco de reconhecimento inteiro.
- **Usar `ping` sem laço na demonstração ao vivo.** Ele encerra na hora com
  `Network is unreachable` e não sobra nada na tela para mudar.
- **Aceitar "não funcionou" como resposta.** A aula é sobre a diferença entre
  não ter caminho e ser recusado. Insista na distinção.

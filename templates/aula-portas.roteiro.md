# AULA — Portas e conexões TCP

**Duração:** 1h30 · **Pré-requisito:** nenhum — primeira aula do curso · **Cenário:** `aula-portas`

A única aula da plataforma em que a turma inteira compartilha uma rede. Cada
aluno sobe o próprio lab — um container só, chamado `pc` — mas todos caem na
mesma faixa `10.99.0.0/24`. É de propósito: hoje o assunto é falar com o
colega de verdade, não com um alvo fabricado só para o exercício.

> **Antes de começar:** peça para todo mundo subir o lab `aula-portas` *antes*
> de começar a explicar qualquer coisa — a contagem de "quantas máquinas estão
> no ar" no primeiro `descobrir` só faz sentido se a turma já estiver toda
> dentro. Quem entrar atrasado vai simplesmente ver mais uma linha aparecer
> numa próxima rodada; não é motivo para recomeçar a explicação.

**A ideia que a aula precisa deixar plantada:** para uma máquina falar com a
outra faltam três coisas, não uma — um endereço, uma porta, e alguém
escutando do outro lado. A aula introduz as três, uma de cada vez, e cada
etapa existe para a turma sentir a falta de uma delas antes de ganhá-la.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:10 | Abertura | Quem está aqui, e por que a rede é compartilhada hoje |
| 0:10 – 0:25 | Endereço | `descobrir` acha os colegas |
| 0:25 – 0:40 | Porta sem ninguém atrás | `connection refused`, de propósito |
| 0:40 – 0:55 | Alguém escutando | `escutar` e `conectar`, e a porta que é recurso exclusivo |
| 0:55 – 1:00 | Pausa | — |
| 1:00 – 1:15 | Ver os pacotes | `tcpdump` na própria conversa, em texto claro |
| 1:15 – 1:25 | Além do `nc` | `nmap`, e o gancho do shell reverso |
| 1:25 – 1:30 | Fechamento | Nomear os três ingredientes e o gancho para a próxima |

---

## 0:00 – 0:10 · Abertura

**Objetivo:** deixar claro que hoje é diferente — a rede é de verdade, com
gente de verdade do outro lado.

> "Toda aula depois de hoje, cada um de vocês vai ter o próprio cenário
> isolado, sem ninguém mais dentro. Hoje é a exceção: todo mundo está na
> mesma rede, `10.99.0.0/24`, ao mesmo tempo. O motivo é simples — o assunto
> de hoje é *conversar*, e conversar precisa de outra pessoa do outro lado."

Peça que abram o terminal do nó `pc`. Mostre o `motd` que aparece ao entrar —
os três comandos do dia já estão ali, e o fonte de cada um está em
`/opt/aula/bin`, legível.

> **Nota:** diga isso com todas as letras: **"nenhum dos três comandos de
> hoje é mágica — são scripts curtos, e ler o que eles fazem é metade da
> aula."** Isso muda como a turma trata o resto do dia: em vez de decorar
> comando, ela aprende a checar.

---

## 0:10 – 0:25 · Endereço

**Objetivo:** a primeira das três coisas que faltam para conversar — saber
para onde mandar.

No terminal do `pc`:

```bash
descobrir
```

**O que aparece:**

```
varrendo 10.99.0.0/24 a partir de 10.99.0.4 ...

IP             NOME
10.99.0.4      abc123-pc      <- você
10.99.0.7      def456-pc

2 máquinas no ar.
```

Se a turma inteira já subiu o lab, cada aluno deve ver todos os colegas na
lista — inclusive você, se estiver com o seu próprio lab aberto no projetor.

> "Como é que isso funciona? Não existe lista de presença em lugar nenhum —
> o `descobrir` **pergunta** para cada endereço possível da rede, um por um,
> e anota quem respondeu."

Mande alguém ler o fonte, em voz alta, junto com você:

```bash
less /opt/aula/bin/descobrir
```

Aponte o miolo: é um `ping` para cada um dos 254 endereços possíveis
(`10.99.0.1` até `10.99.0.254`), em lotes de 32 ao mesmo tempo para não
estourar o limite de processos do container. Quem responde ao ping entra na
lista; quem não responde, não.

> **Nota:** vale a pena perguntar antes de explicar: "por que em lotes de 32,
> e não os 254 de uma vez?" Deixe alguém arriscar. A resposta está no
> comentário do próprio script — 254 processos simultâneos estouram o limite
> de um container, e o erro (`fork: Resource temporarily unavailable`) mata a
> varredura pela metade sem avisar que o resultado ficou incompleto. É a
> mesma lição de "ferramenta falha silenciosamente" que vai reaparecer em
> aulas futuras.

Anote no quadro o IP de dois ou três alunos — vai precisar deles no próximo
bloco.

---

## 0:25 – 0:40 · Porta sem ninguém atrás

**Objetivo:** provocar o erro antes de resolver o problema. `connection
refused` precisa ser vivido, não só definido.

> "Vocês já sabem o endereço de um colega. Isso basta para conversar?"

Deixe a turma arriscar que sim. Então:

```bash
conectar 10.99.0.7 4444
```

(troque pelo IP de um colega real, combinado no bloco anterior — e que
**ainda não rodou `escutar`**).

**O que acontece:**

```
conectando em 10.99.0.7 na porta 4444 ...
(se conectar, o que você digitar aparece na tela do colega; Ctrl+C encerra)
---
não consegui conectar em 10.99.0.7:4444.

As causas mais comuns, em ordem:
  1. ninguém rodou 'escutar 4444' do outro lado ainda
  ...
```

> "O endereço estava certo. A máquina do colega está ligada — vocês acabaram
> de ver ela no `descobrir`. E mesmo assim, recusou. **Por quê?**"

Deixe a pergunta no ar até alguém chegar perto de "porque não tinha ninguém
esperando". Essa é a segunda coisa que falta: um endereço não é um serviço.
Uma máquina tem 65535 portas possíveis, e "estar ligada" não quer dizer "estar
escutando em nenhuma delas".

> **Nota:** este é o momento mais barato e mais importante da aula — o erro
> já aconteceu, de graça, só de a turma tentar o óbvio antes de ter o
> ingrediente todo. Não pule para a solução ainda; deixe a pergunta "o que
> falta?" ecoar por um minuto antes do próximo bloco responder.

---

## 0:40 – 0:55 · Alguém escutando

**Objetivo:** ganhar a terceira coisa que faltava, ao vivo, em pares — e
sentir que porta é recurso exclusivo.

Organize duplas (ou você e um voluntário, no projetor, primeiro). Um lado
escuta:

```bash
escutar 4444
```

```
abrindo a porta 4444 e esperando...

  seu endereço:  10.99.0.7
  seu colega roda: conectar 10.99.0.7 4444

Quando alguém conectar, o que você digitar aqui aparece lá, e vice-versa.
Atende UMA conexão: quando ela terminar, rode de novo para o próximo.
```

O outro lado, agora sim:

```bash
conectar 10.99.0.7 4444
```

**O que acontece:** os dois terminais ficam ligados — o que um digita aparece
na tela do outro, em tempo real. Deixe a dupla trocar algumas linhas antes de
seguir.

> "Reparem: da primeira vez faltava só isto — **alguém do outro lado, já
> esperando**. O endereço e a porta eram os mesmos de antes."

Agora dois efeitos colaterais, ambos de propósito:

**1. `escutar` atende uma conexão só.** Encerre a conversa (Ctrl+C ou
deixando cair) e peça para um **terceiro** aluno tentar `conectar` na mesma
porta. Vai levar `connection refused` de novo — o servidor já saiu. Quem
escutava precisa rodar `escutar 4444` de novo para o próximo.

> **Nota:** isso costuma confundir na primeira vez, porque a porta "parece"
> ter ficado aberta. Vale provocar de propósito: é a diferença entre um
> serviço que atende uma vez (o `nc` de hoje) e um que fica no ar
> permanentemente (o que a turma vai ver mais adiante no curso, em `web` e
> `juice` do `web-owasp`).

**2. Porta é recurso exclusivo.** Com alguém ainda escutando na `4444`, peça
para um segundo aluno, **na mesma máquina**, tentar:

```bash
escutar 4444
```

**O que acontece:** `Address already in use`. Só um processo pode ficar
escutando na mesma porta ao mesmo tempo — a mesma regra que faz o navegador
de vocês reclamar quando dois programas tentam usar a porta 80.

---

## 0:55 – 1:00 · Pausa

---

## 1:00 – 1:15 · Ver os pacotes

**Objetivo:** dar um rosto ao motivo de a aula insistir tanto em "texto
claro".

Com uma dupla ainda conversando pelo `nc` (peça para reiniciarem se
precisar), um terceiro terminal, na máquina de qualquer um dos dois:

```bash
tcpdump -i eth0 -A port 4444
```

Peça para a dupla digitar qualquer frase na conversa. **O que acontece:** o
texto aparece cru, legível, no meio do despejo de pacotes do `tcpdump` — cada
letra que eles digitaram, exatamente como foi.

> "Ninguém quebrou nada, ninguém interceptou nada de especial. `tcpdump` só
> está olhando o tráfego que já passa por essa interface de rede. **Esta é a
> resposta inteira para 'por que criptografia importa'** — sem ela, qualquer
> um no meio do caminho lê exatamente isso."

> **Nota:** funciona porque a imagem tem a capability `NET_RAW` liberada — de
> propósito, e só nesta rede sem saída para a internet. Não é um poder que
> sobra para o resto do curso.

---

## 1:15 – 1:25 · Além do `nc`

**Objetivo:** mostrar que os mesmos três ingredientes (endereço, porta,
alguém escutando) aparecem em ferramentas mais sérias — e plantar o gancho do
shell reverso, sem se aprofundar ainda.

```bash
nmap -p 1-10000 10.99.0.7
```

(o IP de um colega). **O que aparece:** a lista de portas abertas naquela
máquina — inclusive a `4444`, se alguém ainda estiver com `escutar` rodando.
O `nmap` não faz nada que o `descobrir` já não fizesse em espírito: pergunta,
uma por uma, "tem alguém aqui?" — só que pergunta **porta por porta**, em vez
de máquina por máquina.

Mostre, sem executar a fundo, o comando que fecha o bloco:

```bash
ncat -l 4444 -e /bin/bash
```

> "Isso é `escutar`, só que em vez de abrir uma conversa de texto, entrega um
> **terminal** para quem conectar. É o exemplo mais clássico de shell
> reverso que existe, e guarda ele — vamos usar essa ideia de novo, contra um
> alvo de verdade, daqui a duas aulas."

---

## 1:25 – 1:30 · Fechamento

**Objetivo:** nomear os três ingredientes, para virarem vocabulário
utilizável no resto do curso.

- **Endereço (IP)** — para onde mandar. `descobrir` é um laço de `ping`
  perguntando quem responde.
- **Porta** — para qual serviço daquela máquina falar. Uma máquina tem
  65535; é o número que separa "o site" de "o e-mail" de qualquer outra
  coisa.
- **Alguém escutando** — porta sem ninguém atrás recusa a conexão na hora.
  É o significado exato de `connection refused`, e vocês provocaram esse
  erro de propósito antes de resolvê-lo.

Três perguntas de verificação, respondidas em voz alta pela turma:

1. Por que `conectar` deu `connection refused` na primeira tentativa, mesmo
   com o IP certo?
2. O que aconteceu quando o segundo aluno tentou `escutar 4444` na mesma
   máquina, e por quê?
3. O que o `tcpdump` mostrou que deveria incomodar vocês?

**Gancho para a próxima aula:**

> "Hoje todo mundo enxergava todo mundo — uma rede só, sem fronteira nenhuma.
> Na próxima aula isso muda: vocês vão ter uma rede com uma fronteira de
> verdade, e o exercício é descobrir onde ela está — porque ela não vem com
> placa."

---

## Apoio ao instrutor

### Comandos de bolso

```bash
descobrir                        # varre a rede da sala e lista quem responde
escutar PORTA                     # abre uma porta e espera UMA conexão
conectar IP PORTA                 # liga na porta que alguém abriu
tcpdump -i eth0 -A port PORTA      # ver o texto da conversa passando cru
nmap -p 1-10000 IP                 # quais portas um colega tem abertas
ncat -l PORTA -e /bin/bash          # gancho: shell reverso, não aprofundar hoje
```

### O cenário

Rede única, compartilhada por toda a turma: `sala`, `10.99.0.0/24`. Cada
aluno tem seu próprio nó `pc`; os IPs finais mudam conforme quem já subiu o
lab. `descobrir`, `escutar` e `conectar` vêm de
`github.com/Doctorspeppers/aula-portas` (tag fixa na imagem, não `main` —
confira a versão no `Dockerfile` se algo parecer diferente do esperado).

### Se der errado

**"`descobrir` só mostra a mim mesmo."** Ninguém mais subiu o lab ainda, ou
subiu e destruiu antes da hora. Peça para confirmarem no painel e rodar de
novo — não precisa reiniciar nada.

**"`conectar` funciona na primeira tentativa, sem `connection refused`."**
Alguém já estava com `escutar` rodando naquela porta, provavelmente sobrando
de um teste anterior. Escolha outra porta e repita a demonstração.

**"Ninguém consegue ver os pacotes com `tcpdump`."** Confira o nome da
interface — deveria ser `eth0`, mas confirme com `ip addr` se a imagem
mudar. Confirme também que a conversa está mesmo acontecendo na porta que
você está filtrando.

### O que costuma dar errado na condução

- **Explicar o `connection refused` em vez de provocá-lo.** O erro só ensina
  se a turma tentar o comando óbvio e levar a recusa na cara antes de você
  explicar por quê.
- **Deixar o `tcpdump` para o fim do tempo.** É o momento com maior impacto
  visual do dia — não vale cortar por pressa.
- **Aprofundar demais no `ncat -e`.** É gancho, não aula. O shell reverso de
  verdade, contra um alvo vulnerável, é o clímax de duas aulas à frente — se
  a turma já "descobrir tudo" hoje, perde a surpresa de lá.

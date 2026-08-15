# AULA — OWASP Top 10 na prática

**Duração:** 2h · **Pré-requisito:** AULA Pivoting · **Cenário:** `web-owasp`

Nas duas aulas passadas a rede era o assunto: uma fronteira que existe, e um
caminho que se ganha. Hoje a rede desaparece do roteiro — um segmento só, sem
segmentação para investigar — e o que sobra é só a aplicação. É de propósito:
a injeção de comando que abriu a aula de pivoting não foi sobre rede nenhuma,
foi sobre um formulário que confiou demais no que a turma digitou. Hoje essa
mesma ideia aparece em mais três roupas diferentes.

> **Antes de começar:** suba `web-owasp` você mesmo antes da aula e confirme
> os dois subdomínios (`dvwa-<slug>` e `juice-<slug>`) respondendo, mais o
> passo de setup do DVWA — a mesma etapa da aula de pivoting, e o mesmo erro
> se for esquecida.

**A ideia que a aula precisa deixar plantada:** injeção de comando, injeção
de SQL e XSS não são três bugs diferentes para decorar. São a mesma falha —
confiar em entrada sem checar — aparecendo em três lugares onde o dado
digitado vira código: um comando de sistema, uma consulta ao banco, uma
página no navegador de outra pessoa.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:10 | Abertura | Da rede para a aplicação: o que muda e o que não muda |
| 0:10 – 0:30 | SQL Injection | A mesma injeção da aula passada, num banco de dados |
| 0:30 – 0:50 | Login sem senha | Bypass de autenticação pela mesma falha |
| 0:50 – 0:55 | Pausa | — |
| 0:55 – 1:20 | A porta que só estava escondida | Controle de acesso quebrado (IDOR / forced browsing) |
| 1:20 – 1:45 | O script no navegador do outro | XSS refletido |
| 1:45 – 2:00 | Fechamento | O fio condutor das quatro falhas, e o gancho para a próxima |

---

## 0:00 – 0:10 · Abertura

**Objetivo:** deixar claro que hoje muda o alvo, não a lógica.

> "Nas últimas duas aulas, a pergunta era 'até onde eu alcanço' — rede, rota,
> pivô. Hoje tem só uma rede, sem fronteira nenhuma para descobrir. As duas
> aplicações de hoje estão lado a lado, sem segmentação — de propósito, para
> o assunto ser só a aplicação."

Peça que subam o lab `web-owasp` e abram o terminal da `estacao` — hoje ela
serve só de base para os poucos comandos de terminal do dia; o grosso da
aula acontece no navegador.

> "Lembram do formulário de ping que executava o que vocês digitavam? Hoje
> vocês vão ver essa mesma ideia — confiar demais na entrada — aparecer mais
> três vezes, em três lugares diferentes. No fim da aula, o exercício é
> vocês nomearem o que é igual em todas."

---

## 0:10 – 0:30 · SQL Injection

**Objetivo:** ver a injeção de comando da aula passada reaparecer, agora
dentro de uma consulta a banco de dados.

Abram `https://dvwa-<slug>.labs.dominio.com`. Se for a primeira vez neste
lab: **Create/Reset Database**, login `admin`/`password`, **DVWA Security**
→ **Low** — os mesmos três passos da aula de pivoting.

Vão ao módulo **SQL Injection**. O campo pede um ID de usuário e devolve
nome e sobrenome. Uso normal primeiro:

```
1
```

Mostra um usuário. Agora a pergunta de sempre:

> "Se esse campo está montando uma consulta ao banco com o número que eu
> digito, o que mais eu posso colocar ali?"

```
1' OR '1'='1
```

**O que acontece:** a página devolve **todos** os usuários cadastrados, não
só o `1`. A condição `'1'='1'` é sempre verdadeira, e a consulta que a
aplicação montou por baixo virou, sem que ela soubesse, "me devolva todo
mundo".

> **Nota:** faça a ponte explícita com a aula passada. Lá, o campo montava
> um comando de shell (`ping <entrada>`); aqui, monta uma consulta SQL
> (`SELECT ... WHERE id = '<entrada>'`). A falha é idêntica — só o
> intérprete do outro lado mudou.

Peça para tentarem descobrir a versão do banco, sem que ninguém explique o
payload antes:

```
1' UNION SELECT user(), version() -- -
```

Se ninguém chegar sozinho, mostre e explique cada parte: o `UNION SELECT`
gruda uma segunda consulta na primeira, e o `-- -` comenta o resto da query
original para ela não quebrar a sintaxe.

---

## 0:30 – 0:50 · Login sem senha

**Objetivo:** a mesma falha, agora quebrando autenticação em vez de
devolver dados.

Troquem para `https://juice-<slug>.labs.dominio.com`. Sem contar o que vai
acontecer, peçam que abram a tela de login e tentem entrar com qualquer
e-mail e senha inventados — vai falhar, como esperado.

Agora, no campo de **e-mail**, o payload:

```
' OR 1=1--
```

E qualquer coisa no campo de senha.

**O que acontece:** login bem-sucedido — como administrador da loja, sem
saber a senha de ninguém.

> "O que isso quer dizer sobre como a tela de login checa vocês? Ela também
> monta uma consulta — `SELECT * FROM users WHERE email = '<isto>' AND
> password = '<aquilo>'` — e `' OR 1=1--` faz a mesma coisa que fez no campo
> de ID: transforma a condição inteira em 'sempre verdadeiro', e comenta o
> resto. A consulta acha o primeiro usuário da tabela e deixa vocês entrarem
> como ele."

Feche o bloco nomeando a categoria: isto não é mais "vazar dado", é
**autenticação quebrada** — a mesma técnica, injeção, com uma consequência
mais séria.

---

## 0:50 – 0:55 · Pausa

---

## 0:55 – 1:20 · A porta que só estava escondida

**Objetivo:** uma falha que não depende de injetar nada — só de perceber que
"escondido" não é "protegido".

Ainda logados como administrador no Juice Shop, peça que abram o menu do
usuário. Não há link visível para uma área administrativa. Pergunte:

> "Será que essa área não existe, ou só não tem um botão até ela?"

Peça que tentem, direto na barra de endereço:

```
https://juice-<slug>.labs.dominio.com/#/administration
```

**O que acontece:** a página abre — uma listagem completa de usuários
cadastrados, incluindo hashes de senha. Nada foi "hackeado" no sentido de
explorar um bug de código; a rota sempre existiu no site, só não tinha link
apontando para ela.

> **Nota:** esta é a categoria mais fácil de a turma subestimar, porque
> parece "só adivinhar uma URL". É exatamente por isso que vale o tempo:
> **controle de acesso quebrado** é consistentemente a falha mais comum em
> aplicações reais, e boa parte dela é isto — confiar que ninguém vai
> tentar, em vez de checar permissão de verdade no servidor.

Se sobrar tempo, mostre a variação de IDOR (*insecure direct object
reference*): abrir o carrinho de outra pessoa trocando o número de um ID na
requisição (visível pelas ferramentas de desenvolvedor do navegador, aba
Network) — mesma categoria, outro disfarce: o servidor devolve o recurso
pedido sem checar se é **seu**.

---

## 1:20 – 1:45 · O script no navegador do outro

**Objetivo:** fechar o quarteto com a única falha do dia que não ataca o
servidor — ataca quem visita a página depois.

Voltem ao DVWA, módulo **XSS (Reflected)**. Campo de nome, uso normal
primeiro:

```
Pedro
```

A página devolve "Hello Pedro". Agora:

```html
<script>alert('oi')</script>
```

**O que acontece:** em vez de mostrar o texto, o navegador **executa** o
script — um alerta aparece na tela. O campo que devia devolver um nome
devolveu código, e o navegador não teve como saber a diferença.

> "Nas três falhas anteriores, quem sofria era o servidor — devolvendo dado
> que não devia, ou deixando entrar quem não devia. Esta é diferente: o
> alvo agora é **quem vir essa página depois**. Se este link fosse mandado
> para outra pessoa, o `alert` rodaria no navegador dela, não no de vocês."

Troque o payload por algo que deixa a consequência mais concreta:

```html
<script>alert(document.cookie)</script>
```

O cookie de sessão aparece na tela. Nomeie sem rodeio: se em vez de um
`alert` esse script mandasse o cookie para um servidor do atacante, seria o
suficiente para assumir a sessão de quem clicou no link — sem senha nenhuma.

---

## 1:45 – 2:00 · Fechamento

**Objetivo:** amarrar as quatro falhas — e as duas aulas anteriores — num
fio condutor só.

Escreva as quatro no quadro, e peça que a turma preencha "o que a aplicação
confiou sem checar" em cada uma:

| Falha | Onde a entrada virou código | Consequência |
|---|---|---|
| Injeção de comando (aula passada) | comando de shell | execução no servidor |
| SQL Injection | consulta ao banco | vazamento de dado / bypass de login |
| Controle de acesso quebrado | nenhuma injeção — rota sem checagem | acesso a dado/área alheios |
| XSS | página HTML no navegador de outra pessoa | execução no cliente, não no servidor |

> "Três das quatro têm a mesma raiz: uma entrada virou código em algum
> intérprete — shell, SQL, HTML/JS — porque ninguém checou o que estava
> chegando. A quarta, controle de acesso, é diferente de propósito: mostra
> que nem toda falha grave depende de injetar nada. Às vezes basta o
> servidor confiar demais em quem está perguntando."

Três perguntas de verificação, respondidas em voz alta pela turma:

1. O que a injeção de comando (aula passada), o SQL Injection e o XSS têm
   em comum, tecnicamente?
2. Por que "não tem link visível" não é a mesma coisa que "está protegido"?
3. Das quatro falhas de hoje, qual ataca quem *usa* o site em vez de atacar
   o site em si?

**Gancho para a próxima aula:**

> "Vocês já exploraram rede, aplicação e agora as categorias mais comuns de
> falha web. A próxima etapa muda de natureza: em vez de vocês contra o
> cenário, é a turma inteira competindo pelas mesmas flags, com placar ao
> vivo. É o modo CTF."

---

## Apoio ao instrutor

### Payloads de bolso

```
1' OR '1'='1                              -- DVWA SQLi: devolve todos os usuários
1' UNION SELECT user(), version() -- -    -- DVWA SQLi: vaza versão/usuário do banco
' OR 1=1--                                -- Juice Shop login: entra como o 1º usuário da tabela
/#/administration                         -- Juice Shop: painel sem link, sem checagem de papel
<script>alert('oi')</script>              -- DVWA XSS: prova de execução
<script>alert(document.cookie)</script>   -- DVWA XSS: prova de sequestro de sessão
```

### Endereços e credenciais do cenário

| Serviço | Endereço | Credenciais |
|---|---|---|
| DVWA | `dvwa-<slug>.labs.dominio.com` | `admin` / `password`, security **Low** |
| Juice Shop | `juice-<slug>.labs.dominio.com` | sem conta inicial — o login é o próprio exercício |

Confirme os subdomínios exatos no painel antes de ditar qualquer endereço —
o `<slug>` muda por lab.

### Se der errado

**"SQL Injection não devolve nada além do usuário 1."** Confirme o nível de
segurança do DVWA — em Medium/High a entrada é filtrada ou parametrizada e
o payload de hoje não funciona por design.

**"O bypass de login no Juice Shop não funciona."** Confira o payload
exatamente como está escrito, incluindo os dois hífens finais (`--`) — sem
eles a consulta original não é comentada e quebra por erro de sintaxe em
vez de retornar verdadeiro.

**"`/#/administration` dá página em branco."** É esperado se ninguém
estiver logado — algumas versões do Juice Shop exigem sessão ativa (mesmo
que de um usuário comum) para a rota responder. Confirme login feito antes.

**"O `alert` do XSS não aparece."** Alguns navegadores bloqueiam pop-ups
repetidos na mesma aba — trocar de aba ou usar `document.cookie` já
embutido num `console.log` visível no DevTools contorna sem perder o
argumento pedagógico.

### O que costuma dar errado na condução

- **Pular o uso normal de cada campo antes do payload.** Sem ver o
  comportamento esperado primeiro, a turma não percebe *o que* foi
  sequestrado.
- **Não fechar o paralelo com a aula de pivoting no início.** É o que dá
  sentido a gastar 20 minutos numa injeção "só de banco de dados" — sem o
  gancho, parece assunto novo em vez de continuação.
- **Deixar controle de acesso quebrado parecer "sorte de adivinhar a
  URL".** Reforce que, em qualquer aplicação real, rotas administrativas
  são adivinhadas por ferramentas automatizadas em minutos — a defesa nunca
  pode ser "ninguém vai pensar em tentar".

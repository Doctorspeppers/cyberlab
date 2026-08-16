# OFICINA — Sua primeira aplicação com banco de dados

**Duração:** 2h · **Pré-requisito:** nenhum — cenário avulso, fora da trilha de ataque · **Cenário:** `dev-ubuntu`

Todas as outras aulas do curso partem de um alvo já pronto: alguém já
escreveu o DVWA, o Juice Shop, o script `descobrir`. Esta é a única onde a
turma **escreve** a aplicação, do zero, acompanhando você pelo terminal
compartilhado. Não tem exploração hoje — tem `npm install`, uma tabela
criada na mão, e a satisfação de ver o navegador responder algo que a turma
mesma escreveu.

> **Antes de começar:** suba `dev-ubuntu` você mesmo e confirme `node
> --version`, `python3 --version`, `go version` e a conexão com o banco
> (`psql -c "select version();"`, sem precisar de nenhum parâmetro — as
> variáveis `PGHOST`/`PGUSER`/`PGPASSWORD`/`PGDATABASE` já vêm prontas no
> ambiente). Decida **antes** da aula qual linguagem a turma vai usar — o
> roteiro abaixo é em Node/Express porque é o caminho mais curto até "o
> navegador mostra alguma coisa", mas a estação tem Python e Go completos
> se a turma preferir.

**A ideia que a oficina precisa deixar plantada:** um serviço web é só um
programa que escuta uma porta e responde. Não tem mágica de framework
nenhuma escondendo isso — e a prova é que a turma vai escrever um em menos
de dez linhas.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:10 | Abertura | Onde tudo mora, e por que o banco não tem senha difícil |
| 0:10 – 0:30 | O servidor mais simples possível | `express`, uma rota, uma resposta |
| 0:30 – 1:00 | Falando com o banco | `pg`, uma tabela, um `INSERT`, um `SELECT` |
| 1:00 – 1:05 | Pausa | — |
| 1:05 – 1:40 | Uma rota para cada verbo | listar, criar, apagar — um CRUD pequeno |
| 1:40 – 1:55 | Ver no navegador de verdade | Publicar a porta pelo painel |
| 1:55 – 2:00 | Fechamento | O que fica pronto para a turma continuar sozinha |

---

## 0:00 – 0:10 · Abertura

**Objetivo:** situar a turma no ambiente antes de escrever a primeira linha.

> "Hoje não tem alvo vulnerável nenhum — hoje **vocês** são quem escreve o
> código, e eu acompanho pelo mesmo terminal que vocês estão vendo. Cada
> comando que eu rodar, roda no ambiente de vocês também, porque cada um tem
> a própria cópia do lab."

Peça que subam o lab `dev-ubuntu` e abram o terminal do nó `dev`. Mostre que
já existe um segundo nó, `banco` — um Postgres, já criado, já com usuário e
senha prontos:

```bash
psql -c "select current_user, current_database();"
```

**O que aparece:** conecta sem pedir nada — usuário `aluno`, banco
`projeto`. Explique por quê:

> "Essas credenciais não são segredo nenhum, e é de propósito: o objetivo
> de hoje é vocês pensarem em código, não em configuração de ambiente. Numa
> aula de segurança a gente ia reclamar de senha fraca — aqui, senha fraca
> só significa uma coisa a menos atrapalhando."

Mostre o diretório de trabalho:

```bash
pwd    # /root/projeto
```

---

## 0:10 – 0:30 · O servidor mais simples possível

**Objetivo:** sair de "diretório vazio" para "o servidor responde alguma
coisa", o mais rápido possível.

```bash
npm init -y
npm install express
```

Crie `server.js`:

```javascript
const express = require("express");
const app = express();

app.get("/", (req, res) => {
  res.send("funcionando");
});

app.listen(3000, () => console.log("rodando na porta 3000"));
```

```bash
node server.js
```

Num **segundo terminal** do mesmo nó (o painel permite abrir mais de um):

```bash
curl http://localhost:3000/
```

**O que aparece:** `funcionando`.

> "Isso é o servidor inteiro. `app.get` diz 'quando alguém pedir a rota
> `/`, faça isto'. `app.listen(3000)` é literalmente o `escutar` da AULA
> Portas, só que numa linguagem diferente — abrir uma porta e esperar. Todo
> framework web que existe é uma variação disso."

---

## 0:30 – 1:00 · Falando com o banco

**Objetivo:** conectar a aplicação ao Postgres, e ver o primeiro dado ir e
voltar.

Pare o servidor (`Ctrl+C` no primeiro terminal) e instale o cliente:

```bash
npm install pg
```

Crie a tabela, direto pelo `psql` — hoje não é aula de SQL, então faça isso
junto com a turma sem se alongar:

```bash
psql -c "CREATE TABLE tarefas (id SERIAL PRIMARY KEY, titulo TEXT NOT NULL, feita BOOLEAN DEFAULT false);"
psql -c "INSERT INTO tarefas (titulo) VALUES ('primeira tarefa');"
```

Agora, em `server.js`, adicione a conexão **antes** das rotas:

```javascript
const { Pool } = require("pg");
const pool = new Pool();   // sem argumento nenhum: usa PGHOST/PGUSER/PGPASSWORD/PGDATABASE do ambiente
```

E uma rota nova:

```javascript
app.get("/tarefas", async (req, res) => {
  const r = await pool.query("SELECT * FROM tarefas ORDER BY id");
  res.json(r.rows);
});
```

```bash
node server.js
```

```bash
curl http://localhost:3000/tarefas
```

**O que aparece:** um JSON com a tarefa criada pelo `psql` — a aplicação
acabou de ler um dado que ela nunca escreveu.

> **Nota:** o `new Pool()` sem parâmetro é o momento de maior valor prático
> do bloco. A turma vai perguntar "onde estão o usuário e a senha?" —
> mostre `env | grep PG` de novo e explique que a biblioteca `pg` lê essas
> variáveis sozinha. É o mesmo padrão de "configuração fora do código" que
> qualquer aplicação séria usa — só que hoje, sem CI/CD nem segredo
> nenhum por trás, dá para ver isso nu.

> **Se `pool.query` travar ou der erro de conexão:** confirme `echo
> $PGHOST` — deve ser `banco`, o nome do nó. Se estiver vazio, o terminal
> foi aberto antes do provisionamento terminar; feche e abra de novo.

---

## 1:00 – 1:05 · Pausa

---

## 1:05 – 1:40 · Uma rota para cada verbo

**Objetivo:** sair de "uma rota que lê" para um CRUD pequeno — criar e
apagar, não só listar.

Criar uma tarefa:

```javascript
app.use(express.json());

app.post("/tarefas", async (req, res) => {
  const r = await pool.query(
    "INSERT INTO tarefas (titulo) VALUES ($1) RETURNING *",
    [req.body.titulo]
  );
  res.status(201).json(r.rows[0]);
});
```

> **Nota:** pare aqui e pergunte por que o código usa `$1` e um array, em
> vez de colar `req.body.titulo` direto dentro da string do SQL. Deixe
> algum aluno arriscar "porque dá pra por bug". É a resposta certa — e é
> literalmente a raiz do SQL Injection que a turma vai explorar a fundo na
> AULA de OWASP. Aqui não é aula de segurança, mas o hábito começa hoje:
> **parâmetro, nunca concatenação.**

Teste:

```bash
curl -X POST http://localhost:3000/tarefas -H "Content-Type: application/json" -d '{"titulo":"segunda tarefa"}'
curl http://localhost:3000/tarefas
```

Marcar como feita, e apagar:

```javascript
app.put("/tarefas/:id/feita", async (req, res) => {
  await pool.query("UPDATE tarefas SET feita = true WHERE id = $1", [req.params.id]);
  res.sendStatus(204);
});

app.delete("/tarefas/:id", async (req, res) => {
  await pool.query("DELETE FROM tarefas WHERE id = $1", [req.params.id]);
  res.sendStatus(204);
});
```

```bash
curl -X PUT http://localhost:3000/tarefas/1/feita
curl -X DELETE http://localhost:3000/tarefas/2
curl http://localhost:3000/tarefas
```

Deixe a turma comparar o `id` de cada uma antes e depois — é a prova de que
as quatro rotas realmente mudam o mesmo dado no Postgres.

---

## 1:40 – 1:55 · Ver no navegador de verdade

**Objetivo:** sair do `curl` e ver a própria aplicação abrir num navegador,
como qualquer site.

> "Até agora vocês só testaram com `curl`, de dentro do próprio container.
> Vamos publicar essa porta para o navegador de verdade conseguir chegar
> nela de fora."

Com `node server.js` ainda rodando, peça que publiquem a porta `3000` pelo
painel (o mesmo lugar onde se conecta e desconecta rede, nas aulas de
segmentação). Abra o link que o painel gera.

> **Nota:** se alguém publicar a porta **antes** de rodar `node server.js`,
> a página vai dar erro de conexão — não porque a plataforma quebrou, mas
> porque não tem ningém escutando do outro lado ainda. É o mesmo
> `connection refused` da AULA Portas, só que com um nome mais bonito
> (`Bad Gateway` ou parecido, dependendo do proxy). Vale a pena provocar
> esse erro de propósito, rapidamente, antes de subir o servidor — a turma
> já viu esse conceito, e reconhecer é melhor que só ouvir de novo.

Peça que abram `/tarefas` no navegador publicado e vejam o JSON puro. Se
alguém quiser ir além, sugira devolver HTML em vez de JSON na rota `/` —
mas isso é extensão, não é o núcleo do exercício de hoje.

---

## 1:55 – 2:00 · Fechamento

> "Em duas horas vocês escreveram um servidor web com banco de dados atrás,
> as quatro operações básicas de qualquer CRUD, e publicaram isso para o
> navegador. Não teve framework escondendo nada de vocês — cada peça que
> apareceu, vocês escreveram ou viram exatamente onde ela mora."

Três perguntas de verificação:

1. O que exatamente `app.listen(3000)` faz, em termos do que a AULA Portas
   já ensinou sobre portas?
2. Por que a rota de criar tarefa usa `$1` em vez de montar a string do SQL
   direto com o que o usuário mandou?
3. Se o `psql` direto no terminal e a rota `/tarefas` mostram o mesmo dado,
   o que isso prova sobre onde a informação realmente mora?

Este cenário não tem gancho para "a próxima aula" — é avulso, para quem
quiser um contato inicial com desenvolvimento web antes ou depois da trilha
de segurança. Se a turma vier da trilha de ataque, vale fechar assim:

> "Cada vulnerabilidade que vocês exploraram até aqui começou exatamente
> como o código de hoje — alguém escrevendo uma rota, rápido, sem pensar no
> que uma entrada maliciosa faria. Vocês acabaram de escrever o código do
> outro lado."

---

## Apoio ao instrutor

### Comandos de bolso

```bash
node --version; python3 --version; go version   # confirmar toolchain
psql -c "select version();"                      # confirmar banco, sem parâmetro nenhum
env | grep PG                                    # credenciais do banco, já no ambiente
npm init -y && npm install express pg            # bootstrap do projeto
node server.js                                   # rodar o servidor
```

### O cenário

Um nó (`dev`) com Node 24, Python 3.12 e Go 1.26, mais um `banco`
(`postgres:17-alpine`) numa rede isolada só acessível pelo `dev`. O `dev`
tem saída para a internet (`egress: true`) — sem isso `npm install` não
funciona. Diretório de trabalho: `/root/projeto`, já como `root` (sem
`sudo` — a imagem roda assim de propósito, veja o comentário no
`Dockerfile`). TTL de 12h — mais longo que os cenários de ataque, porque
perder um projeto no meio dói mais do que perder um exploit.

### Se der errado

**"`npm install` trava ou falha."** Confirme que o nó tem mesmo saída para
a internet — `curl -I https://registry.npmjs.org` de dentro do `dev` deve
responder. Sem isso, nenhum `install` funciona, em nenhuma linguagem.

**"`psql` ou `pool.query` não conectam."** Confirme `echo $PGHOST` (deve
ser `banco`) e que o nó `banco` aparece como `running` no painel.

**"A porta publicada dá erro."** Confirme que `node server.js` está
mesmo rodando **no momento** em que a porta foi publicada — publicar antes
de subir o servidor é o erro mais comum do bloco final.

**"Alguém quer usar Python ou Go em vez de Node."** A estação tem os três
completos — o roteiro é só o caminho mais curto testado; adapte o mínimo
necessário (framework web equivalente: Flask/FastAPI para Python,
`net/http` para Go) se a turma preferir, mas avise que os exemplos abaixo
não foram escritos para essas linguagens.

### O que costuma dar errado na condução

- **Se alongar explicando SQL na criação da tabela.** Hoje não é aula de
  banco de dados — o `CREATE TABLE` é meio de campo, não o assunto.
- **Pular a pergunta sobre `$1` vs. concatenação.** É a única ponte
  explícita com a trilha de segurança, e vale o minuto que custa.
- **Deixar a turma publicar a porta cedo demais.** Sem o servidor rodando,
  o primeiro contato com "publicar porta" vira frustração em vez de
  conquista.

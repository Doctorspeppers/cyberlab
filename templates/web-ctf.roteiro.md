# AULA — CTF: a turma inteira contra o mesmo placar

**Duração:** 3h · **Pré-requisito:** AULA OWASP Top 10 · **Cenário:** `web-ctf`

A aula passada fechou com uma promessa: "em vez de vocês contra o cenário, é
a turma inteira competindo pelas mesmas flags, com placar ao vivo". Hoje é
essa aula. O alvo é o mesmo Juice Shop que a turma já visitou — mas hoje ele
tem ~100 falhas catalogadas em vez de duas, cada uma valendo uma flag que
qualquer aluno pode capturar e submeter no [CTFd](https://ctfd.io), com
pontuação e posição no ranking atualizadas na hora.

Não tem passo a passo hoje. A aula é livre: cada aluno escolhe por onde
começar, tenta, erra, pede dica se travar. O papel do instrutor muda de
"conduzir a exploração" para "circular pela sala, dar empurrões pontuais, e
guardar dois ou três desafios para resolver ao vivo no fechamento" — os que
a turma não conseguiu sozinha, ou os que valem a pena ver resolvidos com
calma depois da adrenalina da competição.

**A diferença estrutural de hoje, que muda como o lab é preparado:** todo
lab anterior desta plataforma seguia "cada aluno sobe a própria cópia do
cenário". Hoje não — **o instrutor sobe UMA ÚNICA instância de `web-ctf`, e
a turma inteira entra pelos mesmos dois endereços.** Ver `web-ctf.yml` para
o porquê disso ser suficiente (a competição acontece contra endereços HTTP
públicos, não por conectividade direta entre labs). Quem quiser terminal
com ferramentas de linha de comando (`sqlmap`, `hydra`, `hashcat`) — não é
obrigatório, a maioria dos desafios não precisa — sobe pelo próprio painel
o template avulso **`atacante`**, feito exatamente para isso: um Kali sem
alvo dentro, com saída para a internet, para atacar o `web-ctf` (ou
qualquer outro alvo exposto) pelo endereço público.

---

> **Antes de começar (procedimento único, feito uma vez pelo instrutor —
> reserve uns 20 minutos, de preferência no dia anterior):**
>
> **0. Puxe a imagem do `atacante` no host, uma vez, antes de qualquer
> aluno tentar** (`docker pull registry.labs.pepper.dev.br/cyberlab/atacante:1`
> na VPS): ela tem ~1,4GB, e o primeiro pull automático (pelo painel) só
> corre risco se todo mundo tentar ao mesmo tempo e o registry engasgar —
> pré-puxar uma vez evita a torcida coletiva no início da aula.
>
> **1. Suba o lab `web-ctf` no painel** e confirme os dois subdomínios
> (`juice-<slug>` e `ctf-<slug>`) respondendo no navegador.
>
> **2. Gere o arquivo de desafios do Juice Shop**, na sua própria máquina
> (não dentro do lab — precisa de Node.js 18+ e acesso à internet para
> baixar o pacote):
>
> ```bash
> npx --yes juice-shop-ctf-cli --config config.yml --output juice-shop.csv
> ```
>
> com um `config.yml` assim:
>
> ```yaml
> ctfFramework: CTFd
> juiceShopUrl: https://juice-<slug>.labs.dominio.com
> ctfKey: chave-ctf-aula-2026   # tem que ser IDÊNTICA ao CTF_KEY do web-ctf.yml
> insertHints: free
> ```
>
> Apesar da extensão `.csv` no nome, o resultado é mesmo um CSV — a
> mensagem do próprio `juice-shop-ctf-cli` ("Backup archive written to...")
> engana; **não é o formato de backup completo do CTFd**, é o formato de
> import de desafios via CSV. Confirme abrindo o arquivo: a primeira linha
> deve ser `name,description,category,value,type,state,...`.
>
> **3. Filtre para os 14 desafios curados de hoje** (a lista completa tem
> mais de 200 — inclui desafios de dificuldade 4 a 6 fora do escopo de uma
> primeira competição). Rode:
>
> ```bash
> python3 -c "
> import csv
> nomes = {'Score Board','Privacy Policy','Zero Stars','Exposed Credentials',
>          'Login Admin','Password Strength','Password Hash Leak',
>          'Admin Section','Five-Star Feedback','View Basket',
>          'Reflected XSS','Weird Crypto','CSRF','SSRF'}
> with open('juice-shop.csv', encoding='utf-8-sig') as f:
>     r = csv.DictReader(f)
>     rows = [row for row in r if row['name'] in nomes]
> with open('juice-shop-curado.csv', 'w', newline='', encoding='utf-8') as f:
>     w = csv.DictWriter(f, fieldnames=rows[0].keys())
>     w.writeheader()
>     w.writerows(rows)
> print(len(rows), 'desafios filtrados')
> "
> ```
>
> Confirme que a saída é `14 desafios filtrados` — se vier menos, algum nome
> mudou de versão do Juice Shop para outra; abra o CSV completo e ajuste os
> nomes na lista antes de prosseguir.
>
> **4. Configure o CTFd** em `https://ctf-<slug>.labs.dominio.com/setup`:
> nome da CTF, conta de admin, modo **Users** (não Teams — mais simples para
> uma primeira competição). Depois de criado, vá em **Admin Panel → Config
> → aba Import**, tipo **Challenges**, e envie `juice-shop-curado.csv`.
> Confirme abrindo `/challenges`: devem aparecer os 14 itens, com categorias
> como *Injection*, *Broken Access Control*, *XSS*.
>
> **5. Anote os dois endereços e leve para a aula.** Nenhum aluno vai
> precisar tocar em `config.yml` nem no CTFd fora do navegador — só criar a
> própria conta em `/register` quando a aula começar.
>
> **Se o CTFd recusar o import com "Importing not currently supported for
> SQLite databases":** o `web-ctf.yml` já sobe o CTFd com MariaDB
> (`ctfd-db`) especificamente por causa disso — confirme que o node subiu e
> que `DATABASE_URL` aponta para ele antes de reportar bug.

**A ideia que a aula precisa deixar plantada:** as ~100 falhas do Juice Shop
não são desafios novos — são as mesmas nove categorias do Top 10 que a
turma já nomeou na AULA OWASP, só que agora a turma decide sozinha qual
técnica usar em qual desafio, sem ninguém apontando o caminho antes.
Reconhecer "isso é a mesma injeção de sempre, só que escondida atrás de uma
tela diferente" é o verdadeiro objetivo — o placar é só o que torna isso
divertido de praticar.

---

## Mapa de tempo

| Tempo | Bloco | O que acontece |
|---|---|---|
| 0:00 – 0:15 | Abertura | As regras do jogo, e por que hoje todo mundo mira nos mesmos dois endereços |
| 0:15 – 0:20 | Cadastro | Conta no CTFd, primeiro contato com o placar |
| 0:20 – 1:10 | CTF livre — aquecimento e nível principal | Tiers 1 e 2: dez desafios, mesmas técnicas da AULA OWASP |
| 1:10 – 1:20 | Pausa | — |
| 1:20 – 2:20 | CTF livre — continuação e bônus | Quem sobrar dos Tiers 1–2, mais CSRF e o bônus SSRF |
| 2:20 – 2:45 | Resolução ao vivo | Os desafios que a turma não pegou sozinha |
| 2:45 – 3:00 | Fechamento | Placar final, e o que vem depois do Top 10 |

---

## 0:00 – 0:15 · Abertura

**Objetivo:** deixar claro que hoje não tem passo a passo, e que "a mesma
técnica escondida atrás de uma tela diferente" é a régua para toda a aula.

> "Da última vez, vocês exploraram DVWA e Juice Shop seguindo o roteiro que
> eu ditava. Hoje o roteiro sou eu apontando dois endereços e um placar —
> o resto é com vocês. O Juice Shop de hoje é o mesmo de antes, só que
> agora ele tem quase cem falhas catalogadas, cada uma virando uma flag que
> vale pontos. Vão aparecer flags que dependem exatamente do que vocês já
> fizeram — SQL Injection pra logar como admin, uma rota escondida, um XSS
> refletido — só que sem eu dizer qual técnica usar em qual desafio."

Explique a mecânica: cada desafio no CTFd tem uma descrição, uma categoria,
uma pontuação e dicas gratuitas (custam zero pontos — use sem medo). Achar
a falha no Juice Shop revela uma flag; essa flag se submete no CTFd para
valer os pontos.

**Onde a flag aparece, exatamente:** no instante em que o desafio é
resolvido, o Juice Shop mostra uma notificação (sino no canto superior
direito) com o nome do desafio e um pequeno ícone de bandeira 🚩 ao lado —
clicar nele copia a flag para a área de transferência. Não é a página do
Score Board que mostra a flag (o Score Board só marca o quê foi resolvido,
sem revelar nada); é essa notificação, e só aparece nela. Mostre isso ao
vivo resolvendo o desafio `Privacy Policy` (o mais simples: só abrir o menu
e clicar em **Privacy Policy**) antes de soltar a turma.

> **Nota:** avise, sem rodeios, que o Juice Shop de hoje é **um só,
> compartilhado por toda a turma** — diferente de todo lab anterior, em que
> cada um tinha sua própria cópia. Isso quer dizer que o estado da
> aplicação (carrinho, feedbacks, cadastros) é visível pra todo mundo. Não
> é bug, é o modelo de hoje: a flag de cada desafio é a mesma pra todos,
> então a corrida é sobre quem resolve e submete primeiro — não sobre
> "estragar" o ambiente de ninguém.

Mostre o placar do CTFd vazio (`/scoreboard`) e diga o óbvio: em uma hora
ele não vai estar mais vazio.

---

## 0:15 – 0:20 · Cadastro

Peça que cada aluno acesse `https://ctf-<slug>.labs.dominio.com/register` e
crie a própria conta (usuário e senha à escolha, sem convite necessário —
modo **Users**). Confirme que todos conseguem ver a lista de 14 desafios em
`/challenges` antes de liberar o início.

Quem quiser usar `hashcat`, `hydra` ou `sqlmap` durante a competição precisa
subir, pelo painel, o **próprio** lab **`atacante`** — é o mesmo Kali de
sempre, avulso, sem alvo dentro; a internet dele é o caminho até os
endereços de hoje. Sem esse lab pessoal, dá pra fazer a aula inteira só no
navegador (a maioria dos catorze desafios não exige terminal nenhum) — avise
que é opcional, não um pré-requisito.

---

## 0:20 – 1:10 · CTF livre — aquecimento e nível principal

**Objetivo:** deixar a turma trabalhar sozinha nos dez desafios centrais,
circulando pela sala para destravar quem travar — sem entregar a resposta
antes da dica gratuita do próprio CTFd ser tentada.

### Tier 1 — Aquecimento (100 pontos, sem exploração de verdade)

| Desafio | Categoria | Como se resolve |
|---|---|---|
| Score Board | Miscellaneous | Achar a própria página do placar dentro do Juice Shop — a mesma lição de "rota sem link visível" da AULA OWASP, agora ao contrário: aqui é para achar, não para restringir. |
| Privacy Policy | Miscellaneous | Só ler a política de privacidade pelo menu. Sem hacking nenhum — o ponto é mostrar que nem todo desafio é ataque. |
| Zero Stars | Improper Input Validation | Tentar enviar uma avaliação de zero estrelas pela UI normal primeiro; se a interface impedir, olhar a chamada de API por trás do formulário. |
| Exposed Credentials | Sensitive Data Exposure | Abrir o DevTools (aba Sources/Network) e procurar uma credencial esquecida no código do lado do cliente — o mesmo "sobrou alguma coisa que ninguém devia ver" do `config.inc.php.bak` da AULA OWASP, só que no JavaScript em vez do servidor. |

### Tier 2 — Nível principal (250 pontos cada)

| Desafio | Categoria | Como se resolve |
|---|---|---|
| Login Admin | Injection | O mesmo bypass de login por SQL Injection da AULA OWASP (`' or 1=1--` e variações), agora contra o formulário do Juice Shop. |
| Password Hash Leak | Sensitive Data Exposure | Com o DevTools aberto na aba Network, achar o endpoint de API que devolve informação do usuário logado — e reparar que ele devolve mais do que devia. |
| Password Strength | Broken Authentication | Logar como admin **sem** SQL Injection: ou adivinhar a senha, ou usar o hash achado no desafio anterior com `hashcat` (no lab pessoal `atacante`, wordlist `rockyou.txt` já descompactada) — dois caminhos, mesmo destino. |
| Admin Section | Broken Access Control | Achar a área administrativa sem link visível — literalmente o `/#/administration` que a AULA OWASP já mostrou, revisitado sem a resposta na tela. |
| Five-Star Feedback | Broken Access Control | Depois de entrar na seção administrativa: apagar todas as avaliações de 5 estrelas por lá. |
| View Basket | Broken Access Control | Um IDOR de verdade: pela aba Network do navegador, achar a chamada que busca o carrinho e trocar o ID por um que não é o seu — a variação de IDOR que a AULA OWASP só citou "se sobrasse tempo". |
| Reflected XSS | XSS | O mesmo XSS refletido da AULA OWASP, mas com uma pegadinha: um `<script>` simples não passa aqui — o payload sugerido no próprio desafio usa `<iframe src="javascript:alert(...)">`. Procurar o parâmetro de busca que devolve o texto digitado na tela. |
| Weird Crypto | Cryptographic Issues | Achar um uso de criptografia claramente errado em algum lugar da aplicação e reportar pelo formulário de contato — a mesma lição do "hash de senha sem sal" (MD5, `5f4dcc3b...`) da AULA OWASP, em uma roupa nova. |

> **Nota de condução:** os desafios do Tier 2 têm dependências entre si de
> propósito — `Password Hash Leak` alimenta `Password Strength`,
> `Admin Section` desbloqueia `Five-Star Feedback`. Se um grupo travar num
> desafio, pergunte primeiro se já resolveu o que ele depende, antes de
> dar qualquer dica nova.

---

## 1:10 – 1:20 · Pausa

---

## 1:20 – 2:20 · CTF livre — continuação e bônus

Quem ainda não terminou o Tier 2 continua. Quem terminou avança para o
bônus:

| Desafio | Categoria | Pontos | Como se resolve |
|---|---|---|---|
| CSRF | Broken Access Control | 450 | A mesma ideia do CSRF de DVWA na AULA OWASP — uma ação (trocar o próprio nome de usuário) disparada de fora do site — só que agora contra uma SPA de verdade, exigindo montar a página maliciosa (o desafio já sugere `htmledit.squarefree.com` para isso). |
| SSRF | Broken Access Control | 1350 | O desafio mais difícil do dia, e de propósito: é a categoria que a AULA OWASP **deixou de fora** ("SSRF exige uma rede com um serviço alcançável só pelo servidor, e a aula de hoje é uma rede só"). Aqui existe esse serviço interno — achá-lo e fazer o próprio Juice Shop pedir por vocês é o desafio. Ofereça como bônus para quem sobrar tempo; não é esperado que a turma toda chegue nele. |

> "Lembram que eu disse, na aula passada, que SSRF ficava de fora porque a
> gente não tinha uma rede com fronteira pra explorar? Hoje tem. É o
> desafio mais caro do placar — não porque é decoração, mas porque
> realmente é o mais difícil do dia."

---

## 2:20 – 2:45 · Resolução ao vivo

**Objetivo:** fechar, com calma e sem pressa de placar, os um ou dois
desafios que a turma não conseguiu sozinha — normalmente `View Basket`
(IDOR pela aba Network é um hábito novo) ou `CSRF` (montar a página externa
trava quem nunca fez isso).

Peça votos rápidos: "quem não conseguiu X?" Escolha os dois desafios com
mais mãos levantadas e resolva-os na tela, pedindo que a turma narre o
próximo passo antes de você executar — o oposto do modelo de aula anterior,
onde você narrava e eles digitavam.

---

## 2:45 – 3:00 · Fechamento

Abra `/scoreboard` do CTFd com a turma toda olhando. Anuncie o top 3, sem
melodrama — o ponto não é competição por si, é reconhecer o padrão.

> "Reparem na coluna de categoria de quem ficou no topo: quase sempre é
> quem pegou os desafios de Broken Access Control e Injection primeiro —
> exatamente as duas categorias que temos martelado desde a AULA de
> Pivoting. A técnica se repete; o que muda é onde ela está escondida."

Três perguntas de verificação, respondidas em voz alta:

1. Dos catorze desafios de hoje, quais dois usam a *mesma* técnica de
   injeção que vocês já tinham feito no DVWA?
2. Por que `View Basket` é uma falha de controle de acesso, e não uma
   injeção?
3. O que faltou na rede da AULA OWASP para o desafio de SSRF ser possível
   lá, e o que mudou hoje?

**Gancho para a próxima aula:** o Top 10 está, na prática, coberto — o que
falta é sair da aplicação isolada e ver essas mesmas falhas dentro de um
alvo com infraestrutura de verdade por trás (autenticação centralizada,
múltiplos serviços, filas). Isso é conversa para depois de ver como a
turma se saiu hoje.

---

## Apoio ao instrutor

### Endereços e credenciais do cenário

| Serviço | Endereço (navegador) | Modo | Observação |
|---|---|---|---|
| Juice Shop | `juice-<slug>.labs.dominio.com` | sem conta inicial | compartilhado por toda a turma — um estado só |
| CTFd | `ctf-<slug>.labs.dominio.com` | registro livre (`/register`), modo Users | cada aluno cria a própria conta no início da aula |
| Lab `atacante` (opcional) | — | template avulso, um por aluno | sobe pelo painel; dá terminal com `sqlmap`, `hydra`, `hashcat`, `rockyou.txt` |

### Comandos de bolso (no lab pessoal `atacante`)

Do lab `atacante` de cada aluno até o Juice Shop compartilhado só existe o
caminho público — o hostname interno `juice` não existe fora do lab do
instrutor, então todo comando mira o subdomínio exposto, não uma porta
interna:

```bash
# quebrar o hash vazado em Password Hash Leak
hashcat -m 0 -a 0 hash.txt /usr/share/wordlists/rockyou.txt

# força bruta alternativa contra o login, se a turma preferir esse caminho
# (troque <slug> pelo slug do lab web-ctf do instrutor, não o do próprio atacante)
hydra -l admin@juice-sh.op -P /usr/share/wordlists/rockyou.txt \
  juice-<slug>.labs.dominio.com https-post-form \
  "/rest/user/login:email=^USER^&password=^PASS^:Invalid email or password"
```

### Se der errado

**"Resolvi o desafio no Juice Shop e não apareceu flag em lugar nenhum."**
Falta a variável `NODE_CONFIG` do node `juice` (já vem no `web-ctf.yml`) —
sem ela, `ctf.showFlagsInNotifications` fica `false` (padrão do Juice
Shop) e a notificação de "desafio resolvido" não inclui a flag, mesmo com
`CTF_KEY` certa. Confirme em
`https://juice-<slug>.labs.dominio.com/rest/admin/application-configuration`
que `ctf.showFlagsInNotifications` está `true`; se não estiver, o node
precisa subir de novo com a variável presente — não tem como ativar isso
depois, em runtime, sem recriar o container.

**"O CSV não importa, erro de SQLite."** O `web-ctf.yml` já sobe MariaDB
(`ctfd-db`) por causa disso — confirme que o node está de pé e que
`DATABASE_URL` do `ctfd` aponta para ele.

**"As flags que o CTFd espera não batem com o que o Juice Shop mostra."**
A causa quase certa é `ctfKey` do `config.yml` diferente do `CTF_KEY` do
node `juice` no `web-ctf.yml` — os dois têm que ser **idênticos**,
caractere por caractere. Se corrigiu depois de já ter importado, regenere o
CSV com a chave certa e reimporte (o import do CTFd substitui desafios com
o mesmo nome, não duplica).

**"Um aluno resolveu um desafio e agora o Juice Shop já mostra como
resolvido para todo mundo."** Esperado — é o preço de ser uma instância
compartilhada. A flag continua igual para todos, então quem ver "já
resolvido" ainda pode (e deve) ir atrás da própria flag e submeter no CTFd
para pontuar.

**"`npx juice-shop-ctf-cli` reclama de campo desconhecido no `config.yml`
(`insertHintUrls`, etc.)."** A versão atual só aceita `ctfFramework`,
`juiceShopUrl`, `ctfKey`, `insertHints` (`none`/`free`/`paid`) e
`countryMapping`. Remova qualquer outro campo.

### O que costuma dar errado na condução

- **Tentar narrar a solução antes de a turma tentar a dica gratuita do
  CTFd.** O modelo de hoje é o oposto do walkthrough guiado — segurar a
  resposta é o que faz o placar significar alguma coisa.
- **Deixar o bônus de SSRF virar o assunto principal da sala.** Ele é
  difícil de propósito; se a energia da turma for toda para lá, o
  aprendizado do Tier 2 (o que realmente conecta com a AULA OWASP) fica
  pela metade.
- **Não avisar, logo na abertura, que o Juice Shop é compartilhado.** Sem
  esse aviso, o primeiro aluno a notar o carrinho de outra pessoa ou um
  feedback apagado vai achar que quebrou alguma coisa, em vez de entender
  que é o formato da aula.
- **Esquecer de regenerar o CSV se o `CTF_KEY` mudar entre o teste do
  instrutor e a aula de verdade.** Flags geradas com uma chave não validam
  contra desafios gerados com outra — e o sintoma ("submeti a flag certa e
  o CTFd recusou") não aponta para a causa óbvia.

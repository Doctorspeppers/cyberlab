package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Doctorspeppers/cyberlab/internal/auth"
	"github.com/Doctorspeppers/cyberlab/internal/store"
	"github.com/Doctorspeppers/cyberlab/internal/store/storetest"
)

// newTestServer monta um servidor com banco limpo. As rotas de autenticação
// não tocam o Docker, então dá para exercitá-las sem daemon.
func newTestServer(t *testing.T) (*Server, http.Handler, *store.Store) {
	t.Helper()

	st, err := store.Open(context.Background(), storetest.DSN(t))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	srv := &Server{
		Store:   st,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test",
		BaseURL: "https://labs.exemplo.com",
	}
	return srv, srv.Routes(), st
}

// criarConta cadastra uma conta com senha já definida.
func criarConta(t *testing.T, st *store.Store, email, role, senha string) store.User {
	t.Helper()

	hash, err := auth.HashPassword(senha)
	if err != nil {
		t.Fatalf("gerar hash: %v", err)
	}
	id, err := st.CreateUser(context.Background(), store.User{
		Email:        email,
		DisplayName:  email,
		Role:         role,
		PasswordHash: hash,
	})
	if err != nil {
		t.Fatalf("criar conta: %v", err)
	}
	u, err := st.GetUser(context.Background(), id)
	if err != nil {
		t.Fatalf("ler conta: %v", err)
	}
	return u
}

func post(t *testing.T, h http.Handler, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("codificar corpo: %v", err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(t *testing.T, h http.Handler, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// login devolve o cookie de sessão de uma conta.
func login(t *testing.T, h http.Handler, email, senha string) *http.Cookie {
	t.Helper()

	rec := post(t, h, "/api/auth/login", map[string]string{"email": email, "password": senha}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login falhou: status %d, corpo %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatal("login não devolveu cookie de sessão")
	return nil
}

func TestLoginESessao(t *testing.T) {
	_, h, st := newTestServer(t)
	criarConta(t, st, "aluno@exemplo.com", store.RoleStudent, "senha-do-aluno")

	t.Run("senha errada é rejeitada", func(t *testing.T) {
		rec := post(t, h, "/api/auth/login", map[string]string{
			"email": "aluno@exemplo.com", "password": "errada",
		}, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, esperado 401", rec.Code)
		}
	})

	t.Run("conta inexistente devolve a mesma resposta que senha errada", func(t *testing.T) {
		// Respostas diferentes permitiriam descobrir quais e-mails existem.
		rec := post(t, h, "/api/auth/login", map[string]string{
			"email": "ninguem@exemplo.com", "password": "errada",
		}, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, esperado 401", rec.Code)
		}
	})

	t.Run("sessão dá acesso ao próprio perfil", func(t *testing.T) {
		cookie := login(t, h, "aluno@exemplo.com", "senha-do-aluno")
		if !cookie.HttpOnly {
			t.Error("o cookie de sessão não é HttpOnly")
		}

		rec := get(t, h, "/api/auth/me", cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, esperado 200", rec.Code)
		}

		var got userView
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decodificar resposta: %v", err)
		}
		if got.Email != "aluno@exemplo.com" {
			t.Errorf("email = %q", got.Email)
		}
	})

	t.Run("sem cookie não passa", func(t *testing.T) {
		if rec := get(t, h, "/api/auth/me", nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, esperado 401", rec.Code)
		}
	})

	t.Run("cookie forjado não passa", func(t *testing.T) {
		falso := &http.Cookie{Name: sessionCookie, Value: "token-inventado"}
		if rec := get(t, h, "/api/auth/me", falso); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, esperado 401", rec.Code)
		}
	})

	t.Run("logout invalida a sessão", func(t *testing.T) {
		cookie := login(t, h, "aluno@exemplo.com", "senha-do-aluno")

		if rec := post(t, h, "/api/auth/logout", nil, cookie); rec.Code != http.StatusNoContent {
			t.Fatalf("logout devolveu %d", rec.Code)
		}
		if rec := get(t, h, "/api/auth/me", cookie); rec.Code != http.StatusUnauthorized {
			t.Errorf("a sessão continuou válida depois do logout: status %d", rec.Code)
		}
	})
}

func TestContaSemSenhaNaoEntra(t *testing.T) {
	// Conta criada por `user add` fica sem senha até aceitar o convite; ela
	// não pode virar uma porta aberta.
	_, h, st := newTestServer(t)
	if _, err := st.CreateUser(context.Background(), store.User{
		Email: "pendente@exemplo.com", DisplayName: "Pendente", Role: store.RoleStudent,
	}); err != nil {
		t.Fatalf("criar conta: %v", err)
	}

	rec := post(t, h, "/api/auth/login", map[string]string{
		"email": "pendente@exemplo.com", "password": "",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, esperado 401", rec.Code)
	}
}

func TestPermissoesDeInstrutor(t *testing.T) {
	_, h, st := newTestServer(t)
	criarConta(t, st, "aluno@exemplo.com", store.RoleStudent, "senha-do-aluno")
	criarConta(t, st, "instrutor@exemplo.com", store.RoleInstructor, "senha-do-instrutor")

	aluno := login(t, h, "aluno@exemplo.com", "senha-do-aluno")
	instrutor := login(t, h, "instrutor@exemplo.com", "senha-do-instrutor")

	t.Run("aluno não cria convite", func(t *testing.T) {
		rec := post(t, h, "/api/invites", map[string]string{"email": "novo@exemplo.com"}, aluno)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, esperado 403", rec.Code)
		}
	})

	t.Run("aluno não lista contas", func(t *testing.T) {
		if rec := get(t, h, "/api/users", aluno); rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, esperado 403", rec.Code)
		}
	})

	t.Run("instrutor cria convite", func(t *testing.T) {
		rec := post(t, h, "/api/invites", map[string]string{"email": "novo@exemplo.com"}, instrutor)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, esperado 201, corpo %s", rec.Code, rec.Body)
		}

		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decodificar resposta: %v", err)
		}
		token, _ := got["token"].(string)
		if token == "" {
			t.Fatal("o convite não devolveu token")
		}

		// O banco só pode ter o hash, nunca o token em claro.
		if _, err := st.PendingInvite(context.Background(), token); err == nil {
			t.Error("o token em claro foi encontrado no banco")
		}
		if _, err := st.PendingInvite(context.Background(), auth.HashToken(token)); err != nil {
			t.Errorf("o hash do token não foi encontrado no banco: %v", err)
		}
	})

	t.Run("convite para e-mail já cadastrado é recusado", func(t *testing.T) {
		rec := post(t, h, "/api/invites", map[string]string{"email": "aluno@exemplo.com"}, instrutor)
		if rec.Code != http.StatusConflict {
			t.Errorf("status = %d, esperado 409", rec.Code)
		}
	})
}

func TestFluxoDeConvite(t *testing.T) {
	_, h, st := newTestServer(t)
	criarConta(t, st, "instrutor@exemplo.com", store.RoleInstructor, "senha-do-instrutor")
	instrutor := login(t, h, "instrutor@exemplo.com", "senha-do-instrutor")

	rec := post(t, h, "/api/invites", map[string]string{
		"email": "convidado@exemplo.com", "role": store.RoleStudent,
	}, instrutor)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar convite: status %d", rec.Code)
	}
	var criado map[string]any
	json.Unmarshal(rec.Body.Bytes(), &criado)
	token := criado["token"].(string)

	t.Run("senha curta é recusada", func(t *testing.T) {
		rec := post(t, h, "/api/invites/accept", map[string]string{
			"token": token, "password": "curta",
		}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, esperado 400", rec.Code)
		}
	})

	t.Run("aceite cria a conta e já autentica", func(t *testing.T) {
		rec := post(t, h, "/api/invites/accept", map[string]string{
			"token": token, "password": "senha-nova-boa", "display_name": "Convidado",
		}, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, esperado 201, corpo %s", rec.Code, rec.Body)
		}

		temSessao := false
		for _, c := range rec.Result().Cookies() {
			if c.Name == sessionCookie && c.Value != "" {
				temSessao = true
			}
		}
		if !temSessao {
			t.Error("o aceite não deixou a pessoa logada")
		}

		u, err := st.GetUserByEmail(context.Background(), "convidado@exemplo.com")
		if err != nil {
			t.Fatalf("conta não foi criada: %v", err)
		}
		if u.Role != store.RoleStudent {
			t.Errorf("papel = %q, esperado student", u.Role)
		}
	})

	t.Run("o mesmo convite não serve duas vezes", func(t *testing.T) {
		rec := post(t, h, "/api/invites/accept", map[string]string{
			"token": token, "password": "outra-senha-boa",
		}, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, esperado 404 — o convite foi reusado", rec.Code)
		}
	})

	t.Run("token inventado não serve", func(t *testing.T) {
		rec := post(t, h, "/api/invites/accept", map[string]string{
			"token": "nao-existe", "password": "senha-qualquer-boa",
		}, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, esperado 404", rec.Code)
		}
	})
}

func TestChavesSSH(t *testing.T) {
	_, h, st := newTestServer(t)
	criarConta(t, st, "a@exemplo.com", store.RoleStudent, "senha-do-aluno-a")
	criarConta(t, st, "b@exemplo.com", store.RoleStudent, "senha-do-aluno-b")

	alunoA := login(t, h, "a@exemplo.com", "senha-do-aluno-a")
	alunoB := login(t, h, "b@exemplo.com", "senha-do-aluno-b")

	const chave = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINouFxJzRj2H92D6XwkDifSEJvBQEB7YjWqhgMWILyDA teste@maquina"

	rec := post(t, h, "/api/ssh-keys", map[string]string{"label": "notebook", "public_key": chave}, alunoA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("cadastrar chave: status %d, corpo %s", rec.Code, rec.Body)
	}
	var criada map[string]string
	json.Unmarshal(rec.Body.Bytes(), &criada)

	t.Run("chave inválida é recusada", func(t *testing.T) {
		rec := post(t, h, "/api/ssh-keys", map[string]string{"public_key": "isso não é chave"}, alunoA)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, esperado 400", rec.Code)
		}
	})

	t.Run("a mesma chave não pode ir para duas contas", func(t *testing.T) {
		// Duas contas com a mesma chave tornariam ambígua a identidade que o
		// bastion resolve.
		rec := post(t, h, "/api/ssh-keys", map[string]string{"public_key": chave}, alunoB)
		if rec.Code != http.StatusConflict {
			t.Errorf("status = %d, esperado 409", rec.Code)
		}
	})

	t.Run("cada um vê só as próprias chaves", func(t *testing.T) {
		rec := get(t, h, "/api/ssh-keys", alunoB)
		var keys []map[string]string
		json.Unmarshal(rec.Body.Bytes(), &keys)
		if len(keys) != 0 {
			t.Errorf("aluno B enxergou %d chaves, esperado 0", len(keys))
		}
	})

	t.Run("ninguém apaga a chave de outro", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/ssh-keys/"+criada["id"], nil)
		req.AddCookie(alunoB)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, esperado 404", rec.Code)
		}
		if keys, _ := st.ListSSHKeys(context.Background(), ""); len(keys) != 0 {
			t.Error("consulta com dono vazio devolveu chaves")
		}
	})
}

func TestCorpoInvalido(t *testing.T) {
	_, h, _ := newTestServer(t)

	t.Run("campo desconhecido é recusado", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
			bytes.NewBufferString(`{"email":"a@b.com","password":"x","admin":true}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, esperado 400", rec.Code)
		}
	})

	t.Run("JSON malformado é recusado", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, esperado 400", rec.Code)
		}
	})
}

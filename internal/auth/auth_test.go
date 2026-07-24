package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordVerifica(t *testing.T) {
	const senha = "uma-senha-boa"

	hash, err := HashPassword(senha)
	if err != nil {
		t.Fatalf("HashPassword falhou: %v", err)
	}
	if strings.Contains(hash, senha) {
		t.Fatal("a senha em claro aparece dentro do hash")
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("hash não está no formato PHC esperado: %q", hash)
	}
	if !VerifyPassword(hash, senha) {
		t.Error("a senha correta foi rejeitada")
	}
	if VerifyPassword(hash, "outra-senha") {
		t.Error("uma senha errada foi aceita")
	}
}

func TestHashPasswordUsaSaltDiferenteACadaVez(t *testing.T) {
	// Hashes iguais para senhas iguais permitiriam descobrir, olhando o
	// banco, quais contas compartilham senha.
	a, err := HashPassword("mesma-senha-aqui")
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword("mesma-senha-aqui")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("a mesma senha produziu hashes idênticos; o salt não está sendo sorteado")
	}
}

func TestHashPasswordRejeitaSenhaCurta(t *testing.T) {
	if _, err := HashPassword("curta"); err == nil {
		t.Error("senha com menos de 8 caracteres foi aceita")
	}
}

func TestVerifyPasswordComHashCorrompido(t *testing.T) {
	casos := []string{
		"",
		"não é um hash",
		"$argon2id$v=19$m=65536,t=3,p=4$salt-invalido",
		"$bcrypt$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",
	}
	for _, h := range casos {
		if VerifyPassword(h, "qualquer-senha") {
			t.Errorf("hash corrompido %q foi aceito", h)
		}
	}
}

func TestNewTokenNaoRepeteEGuardaSoOHash(t *testing.T) {
	vistos := make(map[string]bool)
	for i := 0; i < 200; i++ {
		raw, hashed, err := NewToken()
		if err != nil {
			t.Fatalf("NewToken falhou: %v", err)
		}
		if raw == hashed {
			t.Fatal("o token em claro é igual ao hash gravado")
		}
		if HashToken(raw) != hashed {
			t.Fatal("HashToken não reproduz o hash devolvido por NewToken")
		}
		if vistos[raw] {
			t.Fatal("NewToken repetiu um token")
		}
		vistos[raw] = true
	}
}

// Uma chave ed25519 real, para exercitar o parser de verdade.
const chavePublicaValida = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINouFxJzRj2H92D6XwkDifSEJvBQEB7YjWqhgMWILyDA teste@maquina"

func TestParsePublicKey(t *testing.T) {
	canonical, fp, err := ParsePublicKey(chavePublicaValida)
	if err != nil {
		t.Fatalf("chave válida foi rejeitada: %v", err)
	}
	if !strings.HasPrefix(fp, "SHA256:") {
		t.Errorf("impressão digital %q não está no formato SHA256:", fp)
	}
	if !strings.HasPrefix(canonical, "ssh-ed25519 ") {
		t.Errorf("forma canônica inesperada: %q", canonical)
	}

	// Espaços em volta não podem mudar a identidade da chave.
	_, fp2, err := ParsePublicKey("  " + chavePublicaValida + "  \n")
	if err != nil {
		t.Fatalf("chave com espaços foi rejeitada: %v", err)
	}
	if fp != fp2 {
		t.Error("espaços em volta mudaram a impressão digital")
	}
}

func TestParsePublicKeyRejeitaEntradasInvalidas(t *testing.T) {
	casos := []struct {
		nome, entrada string
	}{
		{"vazia", ""},
		{"só espaços", "   \n  "},
		{"texto solto", "isto não é uma chave"},
		{"base64 sem tipo", "AAAAC3NzaC1lZDI1NTE5AAAAINouFxJzRj2H92D6XwkDifSEJvBQEB7YjWqhgMWILyDA"},
		{"chave privada", "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if _, _, err := ParsePublicKey(c.entrada); err == nil {
				t.Error("entrada inválida foi aceita")
			}
		})
	}
}

// Package storetest dá aos testes um PostgreSQL isolado.
//
// Isolar importa mais do que parece: `go test ./...` roda pacotes em paralelo,
// e sem separação dois pacotes de teste compartilhariam as mesmas tabelas —
// um limpando enquanto o outro trabalha. O sintoma é o pior possível: falha
// que some quando se roda o teste sozinho para investigar.
//
// A separação é por schema do Postgres, não por banco: criar schema é barato,
// e o `search_path` faz as migrations e as consultas caírem nele sem que o
// código de produção precise saber que está num teste.
//
// O pacote entrega apenas o DSN e não conhece o `store`. É de propósito: o
// teste do próprio `store` precisa deste helper, e depender dele criaria um
// ciclo de importação.
package storetest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// EnvDSN é a variável que aponta para o banco de teste.
const EnvDSN = "CYBERLAB_TEST_DB"

// DSN cria um schema exclusivo deste teste e devolve a conexão apontada para
// ele. O schema é removido ao fim. Pula o teste quando não há banco
// configurado.
func DSN(t *testing.T) string {
	t.Helper()

	base := os.Getenv(EnvDSN)
	if base == "" {
		t.Skipf("defina %s para rodar os testes de banco "+
			"(ex.: postgres://cyberlab:cyberlab@127.0.0.1:5432/cyberlab_test?sslmode=disable)", EnvDSN)
	}

	schema := "teste_" + randomSuffix()

	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("abrir banco de teste: %v", err)
	}
	defer admin.Close()

	if _, err := admin.ExecContext(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema de teste: %v", err)
	}

	t.Cleanup(func() {
		cleanup, err := sql.Open("pgx", base)
		if err != nil {
			return
		}
		defer cleanup.Close()
		// Sem o DROP, cada execução deixaria um schema para trás e o banco de
		// teste viraria um cemitério.
		_, _ = cleanup.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	})

	dsn, err := withSearchPath(base, schema)
	if err != nil {
		t.Fatalf("montar DSN de teste: %v", err)
	}
	return dsn
}

func withSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("DSN inválido: %w", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func randomSuffix() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		// Sem entropia o teste ainda roda; só perde o isolamento entre
		// execuções simultâneas, que é raro e visível.
		return "fallback"
	}
	return hex.EncodeToString(b)
}

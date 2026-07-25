package store

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Doctorspeppers/cyberlab/internal/store/storetest"
)

// freshStore devolve um banco isolado deste teste, já migrado e vazio.
func freshStore(t *testing.T) *Store {
	t.Helper()

	s, err := Open(context.Background(), storetest.DSN(t))
	if err != nil {
		t.Fatalf("Open falhou: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestOpenAplicaMigrations confirma que um banco novo sai da Open já com o
// schema aplicado.
func TestOpenAplicaMigrations(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)

	for _, table := range []string{"users", "ssh_keys", "invites", "sessions", "labs", "exposures"} {
		// to_regclass respeita o search_path, então funciona tanto no schema
		// isolado do teste quanto no public de produção.
		var oid sql.NullString
		if err := s.DB.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, table).Scan(&oid); err != nil {
			t.Errorf("consultar tabela %q: %v", table, err)
			continue
		}
		if !oid.Valid {
			t.Errorf("tabela %q não foi criada", table)
		}
	}
}

// TestMigrationsSaoIdempotentes garante que reabrir um banco existente não
// tenta reaplicar o que já rodou. É o caminho normal: todo restart do
// cyberlabd passa por aqui.
func TestMigrationsSaoIdempotentes(t *testing.T) {
	ctx := context.Background()
	// Mesmo schema nas duas aberturas: é o caminho de todo restart.
	dsn := storetest.DSN(t)

	s1, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("primeira Open falhou: %v", err)
	}
	s1.Close()

	s2, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("segunda Open falhou — migrations não são idempotentes: %v", err)
	}
	defer s2.Close()

	var applied int
	if err := s2.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&applied); err != nil {
		t.Fatalf("contar migrations: %v", err)
	}

	names, err := migrationNames()
	if err != nil {
		t.Fatalf("listar migrations: %v", err)
	}
	if applied != len(names) {
		t.Errorf("migrations aplicadas = %d, esperado %d", applied, len(names))
	}
}

// TestForeignKeysAtivas confirma que a chave estrangeira barra um lab
// apontando para um dono inexistente.
func TestForeignKeysAtivas(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO labs (id, slug, owner_id, template, status)
		 VALUES ('l1', 'abc123', 'usuario-inexistente', 'pivoting-basico', 'provisioning')`)
	if err == nil {
		t.Error("inserção com owner_id inexistente foi aceita; foreign_keys não está ativo")
	}
}

// TestHealth cobre o caminho usado pelo /healthz.
func TestHealth(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)

	if err := s.Health(ctx); err != nil {
		t.Errorf("Health devolveu erro num banco recém-aberto: %v", err)
	}
}

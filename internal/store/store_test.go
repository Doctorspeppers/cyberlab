package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestOpenAplicaMigrations confirma que um banco novo sai da Open já com o
// schema aplicado.
func TestOpenAplicaMigrations(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "teste.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open falhou: %v", err)
	}
	defer s.Close()

	for _, table := range []string{"users", "ssh_keys", "invites", "sessions", "labs"} {
		var name string
		err := s.DB.QueryRowContext(ctx,
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("tabela %q não foi criada: %v", table, err)
		}
	}
}

// TestMigrationsSaoIdempotentes garante que reabrir um banco existente não
// tenta reaplicar o que já rodou. É o caminho normal: todo restart do
// cyberlabd passa por aqui.
func TestMigrationsSaoIdempotentes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "teste.db")

	s1, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("primeira Open falhou: %v", err)
	}
	s1.Close()

	s2, err := Open(ctx, path)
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

// TestForeignKeysAtivas verifica o PRAGMA que impede referências órfãs. Sem
// ele o SQLite aceita silenciosamente um lab apontando para um dono que não
// existe.
func TestForeignKeysAtivas(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "teste.db"))
	if err != nil {
		t.Fatalf("Open falhou: %v", err)
	}
	defer s.Close()

	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO labs (id, slug, owner_id, template, status)
		 VALUES ('l1', 'abc123', 'usuario-inexistente', 'pivoting-basico', 'provisioning')`)
	if err == nil {
		t.Error("inserção com owner_id inexistente foi aceita; foreign_keys não está ativo")
	}
}

// TestHealth cobre o caminho usado pelo /healthz.
func TestHealth(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "teste.db"))
	if err != nil {
		t.Fatalf("Open falhou: %v", err)
	}
	defer s.Close()

	if err := s.Health(ctx); err != nil {
		t.Errorf("Health devolveu erro num banco recém-aberto: %v", err)
	}
}

-- Metadados de bundles de cenário enviados por instrutores.
--
-- O conteúdo em si vive no MinIO (chave chave_objeto, formato
-- cenarios/<id>/<versao>/<arquivo>); esta tabela guarda só o que precisa ser
-- consultável — quem enviou, quando, e o sha256 para conferir integridade no
-- download. Fundação para as fases 14-16 (autoria de cenários); nada aqui
-- ainda é lido por elas.

CREATE TABLE scenarios (
    id            TEXT PRIMARY KEY,
    nome          TEXT NOT NULL,
    versao        TEXT NOT NULL,
    autor_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chave_objeto  TEXT NOT NULL,
    tamanho_bytes BIGINT NOT NULL,
    sha256        TEXT NOT NULL,
    criado_em     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Duas versões do mesmo cenário não podem colidir.
CREATE UNIQUE INDEX idx_scenarios_nome_versao ON scenarios(nome, versao);

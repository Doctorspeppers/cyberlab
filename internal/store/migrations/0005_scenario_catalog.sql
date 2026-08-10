-- Catálogo de cenários versionado, com estado. Move a autoria de "editar
-- .yml no servidor e reiniciar" para uma tela — mas o YAML continua sendo a
-- fonte da verdade, só que agora guardado com histórico em vez de sobrescrito.
--
-- O YAML fica em scenario_versions, não em scenarios: publicar não apaga o
-- que estava no ar, e voltar atrás é só trocar qual versão é a corrente.

CREATE TABLE scenarios (
    id            TEXT PRIMARY KEY,
    slug          TEXT NOT NULL UNIQUE,
    nome          TEXT NOT NULL,
    descricao     TEXT NOT NULL DEFAULT '',
    autor_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    estado        TEXT NOT NULL CHECK (estado IN ('rascunho', 'publicado', 'arquivado')) DEFAULT 'rascunho',
    versao_atual  INTEGER NOT NULL,
    criado_em     TIMESTAMPTZ NOT NULL DEFAULT now(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE scenario_versions (
    id          TEXT PRIMARY KEY,
    scenario_id TEXT NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    versao      INTEGER NOT NULL,
    yaml        TEXT NOT NULL,
    notas       TEXT NOT NULL DEFAULT '',
    criado_por  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    criado_em   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (scenario_id, versao)
);

CREATE INDEX idx_scenario_versions_scenario ON scenario_versions(scenario_id);

-- Só cenários publicados entram no catálogo híbrido; esse filtro é o que faz
-- "aluno não vê rascunho" cair de graça — o catálogo é a mesma fonte pra
-- todo mundo, e rascunho nunca é lido por essa consulta.
CREATE INDEX idx_scenarios_estado ON scenarios(estado);

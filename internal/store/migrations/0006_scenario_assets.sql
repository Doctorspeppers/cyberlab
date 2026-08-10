-- Schema para artefatos e imagens de cenário — usado pela fase 16
-- (importadores de ZIP/compose/imagem). Nenhum código desta fase lê ou
-- escreve nestas tabelas; landing antecipado só pra não precisar de outra
-- migração quando a fase 16 chegar.

CREATE TABLE scenario_assets (
    id          TEXT PRIMARY KEY,
    scenario_id TEXT NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    versao      INTEGER NOT NULL,
    tipo        TEXT NOT NULL,
    chave_minio TEXT NOT NULL,
    tamanho     BIGINT NOT NULL,
    sha256      TEXT NOT NULL,
    criado_em   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_scenario_assets_scenario ON scenario_assets(scenario_id, versao);

CREATE TABLE scenario_images (
    id            TEXT PRIMARY KEY,
    scenario_id   TEXT NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    versao        INTEGER NOT NULL,
    node          TEXT NOT NULL,
    tag           TEXT NOT NULL,
    construida_em TIMESTAMPTZ NOT NULL DEFAULT now(),
    tamanho       BIGINT
);

CREATE UNIQUE INDEX idx_scenario_images_target ON scenario_images(scenario_id, versao, node);

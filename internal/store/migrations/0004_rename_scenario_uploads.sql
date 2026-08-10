-- A tabela `scenarios` da fase 13 guarda metadado de upload (nome/versão
-- livres, sem estado, sem YAML) — uma entidade diferente do catálogo
-- versionado que a fase 14 introduz. Renomeia pra abrir espaço pro nome
-- `scenarios` valer para o catálogo de verdade, sem sobrepor os dois
-- conceitos na mesma tabela.

ALTER TABLE scenarios RENAME TO scenario_uploads;
ALTER INDEX idx_scenarios_nome_versao RENAME TO idx_scenario_uploads_nome_versao;

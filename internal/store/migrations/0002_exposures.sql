-- Portas e serviços publicados a partir de um lab.
--
-- Diferente de containers e redes, uma exposição não cabe inteira numa label:
-- o roteamento HTTP do Traefik é gerado a partir daqui, e a faixa de portas de
-- host precisa de um lugar para garantir que duas exposições não briguem pela
-- mesma porta.

CREATE TABLE exposures (
    id         TEXT PRIMARY KEY,
    lab_id     TEXT NOT NULL REFERENCES labs(id) ON DELETE CASCADE,
    slug       TEXT NOT NULL,
    node       TEXT NOT NULL,
    port       INTEGER NOT NULL,                     -- porta dentro do container

    mode       TEXT NOT NULL CHECK (mode IN ('http', 'sidecar', 'native')),

    -- http: subdomínio publicado; vazio nos demais modos
    subdomain  TEXT,
    -- sidecar/native: porta alocada no host; NULL no modo http, que não
    -- consome nenhuma
    host_port  INTEGER,
    -- sidecar: container do proxy, para removê-lo ao desfazer a exposição
    proxy_id   TEXT,

    created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX idx_exposures_lab ON exposures(lab_id);

-- Duas exposições não podem disputar a mesma porta de host nem o mesmo
-- subdomínio. O índice parcial deixa NULL de fora, que é o caso legítimo de
-- vários registros sem porta (modo http) ou sem subdomínio (modos TCP).
CREATE UNIQUE INDEX idx_exposures_host_port ON exposures(host_port) WHERE host_port IS NOT NULL;
CREATE UNIQUE INDEX idx_exposures_subdomain ON exposures(subdomain) WHERE subdomain IS NOT NULL;

-- Um mesmo nó não pode expor a mesma porta duas vezes pelo mesmo modo.
CREATE UNIQUE INDEX idx_exposures_target ON exposures(lab_id, node, port, mode);

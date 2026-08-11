-- Registro das capturas de tráfego (fase 7). O pcap em si não mora aqui:
-- fica no filesystem do próprio container de captura, parado depois que a
-- captura termina — ele só é removido quando o lab é destruído, mesma
-- varredura por label de sempre. Esta tabela só existe pra listar/localizar
-- capturas e guardar quem fez o quê.

CREATE TABLE captures (
    id           TEXT PRIMARY KEY,
    lab_id       TEXT NOT NULL REFERENCES labs(id) ON DELETE CASCADE,
    node         TEXT NOT NULL,
    container_id TEXT NOT NULL,
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    stopped_at   TIMESTAMPTZ,
    created_by   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX idx_captures_lab ON captures(lab_id);

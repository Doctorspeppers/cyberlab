-- Fundação: identidade, convites e o índice de labs.
--
-- O estado real dos labs vive nas labels do Docker, não aqui. Esta tabela
-- guarda só o que não cabe em label — dono, template de origem e os carimbos
-- de tempo que o reaper usa para decidir o que expirou.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    password_hash TEXT,                              -- NULL até o convite ser aceito
    role          TEXT NOT NULL CHECK (role IN ('instructor', 'student')),
    max_labs      INTEGER NOT NULL DEFAULT 2,        -- quota de labs ativos simultâneos
    disabled_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ssh_keys (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label       TEXT NOT NULL,
    public_key  TEXT NOT NULL,
    fingerprint TEXT NOT NULL UNIQUE,                -- o bastion resolve o usuário por aqui
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ssh_keys_user ON ssh_keys(user_id);

CREATE TABLE invites (
    token       TEXT PRIMARY KEY,                    -- hash do token, nunca o token em claro
    email       TEXT NOT NULL,
    role        TEXT NOT NULL CHECK (role IN ('instructor', 'student')),
    created_by  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ,
    accepted_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_invites_email ON invites(email) WHERE accepted_at IS NULL;

CREATE TABLE sessions (
    token      TEXT PRIMARY KEY,                     -- hash do token de sessão
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_agent TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expiry ON sessions(expires_at);

CREATE TABLE labs (
    id            TEXT PRIMARY KEY,
    slug          TEXT NOT NULL UNIQUE,              -- entra em nomes de container, rede e subdomínio
    owner_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template      TEXT NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('provisioning', 'running', 'stopped', 'failed', 'destroying')),
    ttl_hours     INTEGER NOT NULL DEFAULT 8,
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),  -- alimenta o reaper
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    destroyed_at  TIMESTAMPTZ
);

CREATE INDEX idx_labs_owner ON labs(owner_id) WHERE destroyed_at IS NULL;
CREATE INDEX idx_labs_reaper ON labs(last_seen_at) WHERE destroyed_at IS NULL;

-- Two fixed user slots. password_hash is NULL until the person sets it.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    slot          INTEGER NOT NULL UNIQUE CHECK (slot IN (1, 2)),
    name          TEXT    NOT NULL,
    password_hash TEXT,
    created_at    TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- Sessions store only a SHA-256 of the cookie token.
CREATE TABLE sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT    NOT NULL DEFAULT (datetime('now')),
    expires_at TEXT    NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);
CREATE INDEX sessions_expires ON sessions(expires_at);

-- Key/value app settings (e.g. show "valdes av" on the board, milestone 4).
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Separate from player sessions. Only the SHA-256 of each cookie is stored.
CREATE TABLE admin_sessions (
    token_hash TEXT PRIMARY KEY,
    expires_at TEXT NOT NULL
);
CREATE INDEX admin_sessions_expires ON admin_sessions(expires_at);

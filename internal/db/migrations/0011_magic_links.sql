CREATE TABLE magic_links (
    token_hash TEXT    PRIMARY KEY NOT NULL,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    next_path  TEXT    NOT NULL,
    new_email  TEXT,
    expires_at TEXT    NOT NULL
);
CREATE INDEX magic_links_user ON magic_links(user_id);
CREATE INDEX magic_links_expiry ON magic_links(expires_at);

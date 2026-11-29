-- AUTH_MODE=link: each account has one secret personal login URL. Only the
-- SHA-256 of its token is stored; the link is shown once when it is made.
-- NULL = no link yet (e.g. accounts from password mode until an admin reset).
ALTER TABLE users ADD COLUMN login_link_hash TEXT;
ALTER TABLE users ADD COLUMN login_link_at TEXT;
CREATE UNIQUE INDEX users_login_link ON users(login_link_hash) WHERE login_link_hash IS NOT NULL;

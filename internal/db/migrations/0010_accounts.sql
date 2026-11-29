-- migrate:foreign_keys=off
-- Real accounts instead of two fixed slots. Tables other tables reference are
-- rebuilt with foreign keys off (see db.apply); ids are kept, so sessions,
-- lists and everything else keyed by user id stay valid.

-- Board members get a position (1 = creator, 2 = partner) that replaces the
-- user slot in the game: pot.chosen_by bit 1 is position 1, bit 2 position 2,
-- and draws.tmdb_1/tmdb_2 are the proposals of position 1/2. Existing boards
-- have both old users, so position = old slot keeps every mask valid.
CREATE TABLE board_members_new (
    board_id  INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    position  INTEGER NOT NULL CHECK (position IN (1, 2)),
    locked_at TEXT,
    joined_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (board_id, user_id),
    UNIQUE (board_id, position)
);
INSERT INTO board_members_new(board_id, user_id, position, locked_at, joined_at)
    SELECT m.board_id, m.user_id, u.slot, m.locked_at, m.joined_at
    FROM board_members m JOIN users u ON u.id = m.user_id;
DROP TABLE board_members;
ALTER TABLE board_members_new RENAME TO board_members;
CREATE INDEX board_members_user ON board_members(user_id);

-- username: login name, lowercase a-z 0-9 . _ -, 3-32 characters. Existing
-- users get a placeholder here (it starts with dots, which real usernames
-- never do, so it cannot clash); the Go step of this migration derives the
-- real one from the display name (db.fixUsernames).
-- email is unused until a mail-based login method needs it.
CREATE TABLE users_new (
    id            INTEGER PRIMARY KEY,
    username      TEXT    NOT NULL UNIQUE
        CHECK (length(username) BETWEEN 3 AND 32 AND username NOT GLOB '*[^a-z0-9._-]*'),
    name          TEXT    NOT NULL,
    email         TEXT    UNIQUE COLLATE NOCASE,
    password_hash TEXT,
    created_at    TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);
INSERT INTO users_new(id, username, name, password_hash, created_at, updated_at)
    SELECT id, '..' || id, name, password_hash, created_at, updated_at FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

-- Seen films were one global list for the two users. With more accounts a
-- mark is per user and is shown to the user and their board partners only.
-- Old marks go to whoever made them (or the first user).
CREATE TABLE seen_new (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tmdb_id INTEGER NOT NULL REFERENCES movies(tmdb_id),
    seen_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, tmdb_id)
);
INSERT INTO seen_new(user_id, tmdb_id, seen_at)
    SELECT COALESCE(user_id, (SELECT MIN(id) FROM users)), tmdb_id, seen_at FROM seen
    WHERE COALESCE(user_id, (SELECT MIN(id) FROM users)) IS NOT NULL;

CREATE TABLE film_ratings_new (
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    score    INTEGER NOT NULL CHECK (score BETWEEN 1 AND 10),
    rated_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, tmdb_id)
);
INSERT INTO film_ratings_new SELECT user_id, tmdb_id, score, rated_at FROM film_ratings;
DROP TABLE film_ratings;
DROP TABLE seen;
ALTER TABLE seen_new RENAME TO seen;
ALTER TABLE film_ratings_new RENAME TO film_ratings;

-- Single-use sign-up codes created by the admin. Only a SHA-256 of the code
-- is stored; the admin sees the code once.
CREATE TABLE signup_codes (
    id         INTEGER PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    note       TEXT    NOT NULL DEFAULT '',
    created_at TEXT    NOT NULL DEFAULT (datetime('now')),
    expires_at TEXT,
    used_at    TEXT,
    used_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TEXT
);

-- Board invites: lookups go through token_hash. The plain token is kept only
-- so the creator can see the link and QR code again; it is cleared as soon as
-- the invite is used or revoked.
CREATE TABLE board_invites (
    id         INTEGER PRIMARY KEY,
    board_id   INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    token_hash TEXT    NOT NULL UNIQUE,
    token      TEXT,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now')),
    used_at    TEXT,
    used_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TEXT
);
CREATE INDEX board_invites_board ON board_invites(board_id);

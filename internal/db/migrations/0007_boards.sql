-- Multiple scratch boards ("Bräden"). The singleton game row becomes board 1
-- and every per-game table gets a board_id. Old tables are renamed, rebuilt
-- with per-board keys, copied and dropped (children before parents so the
-- foreign keys stay valid inside the migration's transaction).

CREATE TABLE boards (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now')),
    phase      TEXT    NOT NULL DEFAULT 'collect' CHECK (phase IN ('collect', 'reconcile', 'board')),
    slots      INTEGER NOT NULL DEFAULT 0,
    round      INTEGER NOT NULL DEFAULT 0,
    started_at TEXT,
    done_at    TEXT
);

-- Who takes part in a board. locked_at (was users.locked_at) is per board.
CREATE TABLE board_members (
    board_id  INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    locked_at TEXT,
    joined_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (board_id, user_id)
);
CREATE INDEX board_members_user ON board_members(user_id);

-- Board 1 carries over the existing game. On a fresh database the users do
-- not exist yet (they are created after migrations), so no board is made and
-- the first person creates one from /brader.
INSERT INTO boards(id, name, created_by, created_at, phase, slots, round, started_at, done_at)
SELECT 1, 'Vårt bräde', (SELECT id FROM users ORDER BY slot LIMIT 1),
       COALESCE((SELECT MIN(added_at) FROM list_items), datetime('now')),
       g.phase, g.slots, g.round, g.started_at, g.done_at
FROM game g WHERE g.id = 1 AND EXISTS (SELECT 1 FROM users);

INSERT INTO board_members(board_id, user_id, locked_at)
SELECT 1, id, locked_at FROM users WHERE EXISTS (SELECT 1 FROM boards WHERE id = 1);

-- Move the old tables aside.
ALTER TABLE list_items      RENAME TO old_list_items;
ALTER TABLE pot             RENAME TO old_pot;
ALTER TABLE proposals       RENAME TO old_proposals;
ALTER TABLE recon_slots     RENAME TO old_recon_slots;
ALTER TABLE recon_submitted RENAME TO old_recon_submitted;
ALTER TABLE draws           RENAME TO old_draws;
ALTER TABLE bubblare        RENAME TO old_bubblare;
ALTER TABLE board_tiles     RENAME TO old_board_tiles;
ALTER TABLE tonight         RENAME TO old_tonight;
ALTER TABLE swaps           RENAME TO old_swaps;
DROP INDEX IF EXISTS list_items_pos;

CREATE TABLE list_items (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    position INTEGER NOT NULL,
    added_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (board_id, user_id, tmdb_id)
);
CREATE INDEX list_items_pos ON list_items(board_id, user_id, position);

CREATE TABLE pot (
    board_id  INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    tmdb_id   INTEGER NOT NULL REFERENCES movies(tmdb_id),
    chosen_by INTEGER NOT NULL,
    source    TEXT    NOT NULL CHECK (source IN ('main', 'draw')),
    PRIMARY KEY (board_id, tmdb_id)
);

CREATE TABLE recon_slots (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    slot     INTEGER NOT NULL,
    status   TEXT    NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'drawn')),
    PRIMARY KEY (board_id, slot)
);

CREATE TABLE proposals (
    board_id INTEGER NOT NULL,
    user_id  INTEGER NOT NULL REFERENCES users(id),
    slot     INTEGER NOT NULL,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    PRIMARY KEY (board_id, user_id, slot),
    FOREIGN KEY (board_id, slot) REFERENCES recon_slots(board_id, slot) ON DELETE CASCADE
);

CREATE TABLE recon_submitted (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id),
    PRIMARY KEY (board_id, user_id)
);

CREATE TABLE draws (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id   INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    round      INTEGER NOT NULL,
    slot       INTEGER NOT NULL,
    tmdb_1     INTEGER NOT NULL,
    tmdb_2     INTEGER NOT NULL,
    winner     INTEGER,
    outcome    TEXT    NOT NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX draws_board ON draws(board_id, round, slot);

CREATE TABLE bubblare (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    source   TEXT    NOT NULL CHECK (source IN ('draw', 'candidate', 'added')),
    added_by INTEGER REFERENCES users(id),
    added_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (board_id, tmdb_id)
);

-- Tile ids stay globally unique random strings; every lookup also filters
-- on board_id so an id from another board is simply not found.
CREATE TABLE board_tiles (
    id          TEXT    PRIMARY KEY,
    board_id    INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    tmdb_id     INTEGER NOT NULL REFERENCES movies(tmdb_id),
    revealed_at TEXT,
    revealed_by INTEGER REFERENCES users(id),
    UNIQUE (board_id, position),
    UNIQUE (board_id, tmdb_id)
);

CREATE TABLE tonight (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id   INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    tmdb_id    INTEGER NOT NULL REFERENCES movies(tmdb_id),
    source     TEXT    NOT NULL CHECK (source IN ('board', 'bubblare')),
    user_id    INTEGER REFERENCES users(id),
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX tonight_board ON tonight(board_id, id);

CREATE TABLE swaps (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id   INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    rejected   INTEGER NOT NULL REFERENCES movies(tmdb_id),
    chosen     INTEGER NOT NULL REFERENCES movies(tmdb_id),
    user_id    INTEGER REFERENCES users(id),
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX swaps_board ON swaps(board_id, id);

-- Copy existing data into board 1 (nothing to copy on a fresh database).
-- ORDER BY rowid keeps insertion order, which pot and bubblare sort on.
INSERT INTO list_items(board_id, user_id, tmdb_id, position, added_at)
    SELECT 1, user_id, tmdb_id, position, added_at FROM old_list_items ORDER BY rowid;
INSERT INTO pot(board_id, tmdb_id, chosen_by, source)
    SELECT 1, tmdb_id, chosen_by, source FROM old_pot ORDER BY rowid;
INSERT INTO recon_slots(board_id, slot, status)
    SELECT 1, slot, status FROM old_recon_slots ORDER BY slot;
INSERT INTO proposals(board_id, user_id, slot, tmdb_id)
    SELECT 1, user_id, slot, tmdb_id FROM old_proposals;
INSERT INTO recon_submitted(board_id, user_id)
    SELECT 1, user_id FROM old_recon_submitted;
INSERT INTO draws(id, board_id, round, slot, tmdb_1, tmdb_2, winner, outcome, created_at)
    SELECT id, 1, round, slot, tmdb_1, tmdb_2, winner, outcome, created_at FROM old_draws ORDER BY id;
INSERT INTO bubblare(board_id, tmdb_id, source, added_by, added_at)
    SELECT 1, tmdb_id, source, added_by, added_at FROM old_bubblare ORDER BY rowid;
INSERT INTO board_tiles(id, board_id, position, tmdb_id, revealed_at, revealed_by)
    SELECT id, 1, position, tmdb_id, revealed_at, revealed_by FROM old_board_tiles;
INSERT INTO tonight(id, board_id, tmdb_id, source, user_id, created_at)
    SELECT id, 1, tmdb_id, source, user_id, created_at FROM old_tonight ORDER BY id;
INSERT INTO swaps(id, board_id, rejected, chosen, user_id, created_at)
    SELECT id, 1, rejected, chosen, user_id, created_at FROM old_swaps ORDER BY id;

DROP TABLE old_proposals;
DROP TABLE old_recon_submitted;
DROP TABLE old_recon_slots;
DROP TABLE old_list_items;
DROP TABLE old_pot;
DROP TABLE old_draws;
DROP TABLE old_bubblare;
DROP TABLE old_board_tiles;
DROP TABLE old_tonight;
DROP TABLE old_swaps;
DROP TABLE game;
-- users.locked_at is left in place (unused) so this migration does not have
-- to rebuild the users table that other migrations also touch.

ALTER TABLE users ADD COLUMN locked_at TEXT;

-- Each user's private ranked list. position is 0-based and dense.
-- Positions 0..24 are "main"; the rest are bubblare candidates.
CREATE TABLE list_items (
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    position INTEGER NOT NULL,
    added_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, tmdb_id)
);
CREATE INDEX list_items_pos ON list_items(user_id, position);

-- Singleton game state. phase: collect -> reconcile -> board.
CREATE TABLE game (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    phase      TEXT    NOT NULL DEFAULT 'collect',
    slots      INTEGER NOT NULL DEFAULT 0,
    round      INTEGER NOT NULL DEFAULT 0,
    started_at TEXT,
    done_at    TEXT
);
INSERT INTO game(id) VALUES (1);

-- The pot: the 50 films that end up on the board.
-- chosen_by is a bitmask of user slots: 1, 2 or 3 (both).
CREATE TABLE pot (
    tmdb_id   INTEGER PRIMARY KEY REFERENCES movies(tmdb_id),
    chosen_by INTEGER NOT NULL,
    source    TEXT    NOT NULL CHECK (source IN ('main', 'draw'))
);

-- Open reconciliation slots for the current round.
CREATE TABLE recon_slots (
    slot   INTEGER PRIMARY KEY,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'drawn'))
);

-- Hidden proposals for the current round.
CREATE TABLE proposals (
    user_id INTEGER NOT NULL REFERENCES users(id),
    slot    INTEGER NOT NULL REFERENCES recon_slots(slot),
    tmdb_id INTEGER NOT NULL REFERENCES movies(tmdb_id),
    PRIMARY KEY (user_id, slot)
);

CREATE TABLE recon_submitted (
    user_id INTEGER PRIMARY KEY REFERENCES users(id)
);

-- Public result of every slot draw (visible once both have submitted).
-- outcome: same | draw | auto (one proposal was already in the pot) | reopen
CREATE TABLE draws (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    round      INTEGER NOT NULL,
    slot       INTEGER NOT NULL,
    tmdb_1     INTEGER NOT NULL,
    tmdb_2     INTEGER NOT NULL,
    winner     INTEGER,
    outcome    TEXT    NOT NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- Shared bubblare pool (reserves). Visible to both once the board exists.
CREATE TABLE bubblare (
    tmdb_id  INTEGER PRIMARY KEY REFERENCES movies(tmdb_id),
    source   TEXT    NOT NULL CHECK (source IN ('draw', 'candidate', 'added')),
    added_by INTEGER REFERENCES users(id),
    added_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

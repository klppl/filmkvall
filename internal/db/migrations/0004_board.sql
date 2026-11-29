-- The 50-tile scratch board. id is an opaque random string; it is reissued
-- whenever hidden tiles are reshuffled so the client cannot track a film.
CREATE TABLE board_tiles (
    id          TEXT    PRIMARY KEY,
    position    INTEGER NOT NULL UNIQUE,
    tmdb_id     INTEGER NOT NULL UNIQUE REFERENCES movies(tmdb_id),
    revealed_at TEXT,
    revealed_by INTEGER REFERENCES users(id)
);

-- "Kvällens film" history; the latest row is tonight's film.
CREATE TABLE tonight (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    tmdb_id    INTEGER NOT NULL REFERENCES movies(tmdb_id),
    source     TEXT    NOT NULL CHECK (source IN ('board', 'bubblare')),
    user_id    INTEGER REFERENCES users(id),
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- Swap log: X rejected, Y chosen.
CREATE TABLE swaps (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    rejected   INTEGER NOT NULL REFERENCES movies(tmdb_id),
    chosen     INTEGER NOT NULL REFERENCES movies(tmdb_id),
    user_id    INTEGER REFERENCES users(id),
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

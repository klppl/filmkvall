-- "Vi har sett den": a film marked as watched, and private 1-10 ratings that
-- are only shown once both have rated.
CREATE TABLE seen (
    tmdb_id INTEGER PRIMARY KEY REFERENCES movies(tmdb_id),
    user_id INTEGER REFERENCES users(id),
    seen_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE film_ratings (
    user_id  INTEGER NOT NULL REFERENCES users(id),
    tmdb_id  INTEGER NOT NULL REFERENCES seen(tmdb_id),
    score    INTEGER NOT NULL CHECK (score BETWEEN 1 AND 10),
    rated_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, tmdb_id)
);

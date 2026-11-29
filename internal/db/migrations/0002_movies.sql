-- Cached TMDB metadata and MDBList ratings. JSON columns hold small arrays.
CREATE TABLE movies (
    tmdb_id        INTEGER PRIMARY KEY,
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    year           INTEGER NOT NULL DEFAULT 0,
    poster_path    TEXT    NOT NULL DEFAULT '',
    genre_ids      TEXT    NOT NULL DEFAULT '[]',
    overview       TEXT    NOT NULL DEFAULT '',
    runtime        INTEGER NOT NULL DEFAULT 0,
    genres         TEXT    NOT NULL DEFAULT '[]',
    imdb_id        TEXT    NOT NULL DEFAULT '',
    trailer_key    TEXT    NOT NULL DEFAULT '',
    providers      TEXT    NOT NULL DEFAULT '{}',
    details_at     TEXT,
    ratings        TEXT    NOT NULL DEFAULT '[]',
    ratings_at     TEXT,
    updated_at     TEXT    NOT NULL DEFAULT (datetime('now'))
);

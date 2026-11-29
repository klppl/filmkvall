-- Per-board rules chosen at creation and fixed afterwards: board size (an
-- even number of films, 10-100; each main list is size/2), an optional genre
-- lock and optional per-genre minimums for each person's main list.
-- Existing boards keep 50 films and no rules.
ALTER TABLE boards ADD COLUMN size INTEGER NOT NULL DEFAULT 50
    CHECK (size BETWEEN 10 AND 100 AND size % 2 = 0);

-- Genre lock: a film is allowed if it has at least one of these TMDB genres.
-- No rows = no lock.
CREATE TABLE board_genres (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    genre_id INTEGER NOT NULL,
    PRIMARY KEY (board_id, genre_id)
);

-- Genre quotas: each person's main list needs at least minimum films of the
-- genre. A film with several genres counts toward each of them.
CREATE TABLE board_quotas (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    genre_id INTEGER NOT NULL,
    minimum  INTEGER NOT NULL CHECK (minimum >= 1),
    PRIMARY KEY (board_id, genre_id)
);

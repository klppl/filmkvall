-- Half-point ratings (1, 1.5, ... 9.5, 10). SQLite cannot change a column's
-- type or CHECK in place, so film_ratings (as 0010 left it) is rebuilt and
-- its rows copied.
-- No table references film_ratings, so foreign keys can stay on.
CREATE TABLE film_ratings_new (
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    score    REAL    NOT NULL CHECK (score BETWEEN 1 AND 10 AND score * 2 = CAST(score * 2 AS INTEGER)),
    rated_at TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, tmdb_id)
);

INSERT INTO film_ratings_new(user_id, tmdb_id, score, rated_at)
    SELECT user_id, tmdb_id, score, rated_at FROM film_ratings;

DROP TABLE film_ratings;
ALTER TABLE film_ratings_new RENAME TO film_ratings;

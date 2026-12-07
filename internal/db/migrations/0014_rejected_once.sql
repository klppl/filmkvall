-- A film can be rejected (swapped for a reserve or mixed back) once per
-- board. If it turns up again it stays. Earlier swaps count.
CREATE TABLE board_rejects (
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    tmdb_id  INTEGER NOT NULL REFERENCES movies(tmdb_id),
    PRIMARY KEY (board_id, tmdb_id)
);

INSERT OR IGNORE INTO board_rejects(board_id, tmdb_id) SELECT board_id, rejected FROM swaps;

CREATE TABLE work_challenge_saves (
    game_key TEXT PRIMARY KEY CHECK (game_key IN ('mine','factory','farm','convenience-store')),
    revision INTEGER NOT NULL CHECK (revision > 0),
    snapshot TEXT NOT NULL
);
CREATE TABLE work_challenge_records (
    game_key TEXT NOT NULL,
    level INTEGER NOT NULL CHECK (level BETWEEN 0 AND 2),
    best INTEGER NOT NULL,
    completions INTEGER NOT NULL CHECK (completions > 0),
    PRIMARY KEY (game_key, level)
);

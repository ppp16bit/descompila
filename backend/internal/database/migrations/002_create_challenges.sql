CREATE TABLE challenges (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    initial_source TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'archived')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE challenge_test_cases (
    challenge_id TEXT NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    inputs_json TEXT NOT NULL,
    expected_output TEXT NOT NULL,
    PRIMARY KEY (challenge_id, position)
);

CREATE INDEX challenges_status_updated_at_id_idx
    ON challenges (status, updated_at DESC, id ASC);

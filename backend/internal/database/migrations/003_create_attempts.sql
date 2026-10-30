CREATE TABLE attempts (
    id TEXT PRIMARY KEY,
    challenge_id TEXT NOT NULL REFERENCES challenges(id),
    source TEXT NOT NULL,
    snapshot_json TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('running', 'completed', 'interrupted')),
    results_json TEXT NOT NULL,
    passed_count INTEGER NOT NULL,
    total_count INTEGER NOT NULL,
    interruption_reason TEXT NOT NULL,
    created_at TEXT NOT NULL,
    completed_at TEXT
);

CREATE INDEX attempts_challenge_created_at_id_idx
    ON attempts (challenge_id, created_at DESC, id ASC);

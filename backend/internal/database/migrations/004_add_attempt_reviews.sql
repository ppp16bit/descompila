CREATE TABLE attempts_v4 (
    id TEXT PRIMARY KEY,
    challenge_id TEXT NOT NULL REFERENCES challenges(id),
    source TEXT NOT NULL,
    snapshot_json TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('running', 'completed', 'interrupted', 'failed')),
    results_json TEXT NOT NULL,
    passed_count INTEGER NOT NULL,
    total_count INTEGER NOT NULL,
    interruption_reason TEXT NOT NULL,
    created_at TEXT NOT NULL,
    completed_at TEXT
);

INSERT INTO attempts_v4
    (id, challenge_id, source, snapshot_json, state, results_json, passed_count,
     total_count, interruption_reason, created_at, completed_at)
SELECT id, challenge_id, source, snapshot_json, state, results_json, passed_count,
       total_count, interruption_reason, created_at, completed_at
FROM attempts;

DROP TABLE attempts;
ALTER TABLE attempts_v4 RENAME TO attempts;

CREATE INDEX attempts_challenge_created_at_id_idx
    ON attempts (challenge_id, created_at DESC, id ASC);

CREATE TABLE attempt_reviews (
    attempt_id TEXT PRIMARY KEY REFERENCES attempts(id),
    reviewer_name TEXT NOT NULL,
    comment TEXT NOT NULL,
    verdict TEXT NOT NULL CHECK (verdict IN ('approved', 'needs_revision')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

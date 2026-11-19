CREATE TABLE workspace_layouts (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    context TEXT NOT NULL CHECK (context IN ('free', 'challenge', 'room')),
    layout_json TEXT NOT NULL CHECK (length(CAST(layout_json AS BLOB)) BETWEEN 1 AND 16384),
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, context)
);

CREATE INDEX attempts_author_challenge_idx
    ON attempts (author_user_id, challenge_id) WHERE author_user_id IS NOT NULL;

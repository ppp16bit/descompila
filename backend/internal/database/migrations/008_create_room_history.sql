-- Runtime CRDT documents, access codes and participation credentials remain in
-- memory. These records are an audit/history, never a resumable Yjs replica.
CREATE TABLE room_records (
    id TEXT PRIMARY KEY,
    instance_id TEXT NOT NULL,
    title TEXT NOT NULL,
    owner_user_id TEXT REFERENCES users(id),
    class_id TEXT REFERENCES classes(id),
    state TEXT NOT NULL CHECK (state IN ('open','closed','expired','interrupted')),
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    closed_at TEXT,
    CHECK (class_id IS NULL OR owner_user_id IS NOT NULL),
    CHECK ((state = 'open' AND closed_at IS NULL) OR (state <> 'open' AND closed_at IS NOT NULL))
);
CREATE INDEX room_records_owner_created_idx ON room_records(owner_user_id,created_at DESC,id);

CREATE TABLE room_executions (
    id TEXT PRIMARY KEY,
    room_id TEXT NOT NULL REFERENCES room_records(id),
    participant_id TEXT NOT NULL,
    participant_name TEXT NOT NULL,
    user_id TEXT REFERENCES users(id),
    state TEXT NOT NULL CHECK (state IN ('running','finished','interrupted')),
    snapshot_json TEXT NOT NULL,
    result_json TEXT,
    cancellation_reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    finished_at TEXT,
    CHECK ((state = 'running' AND finished_at IS NULL AND result_json IS NULL) OR
           (state = 'finished' AND finished_at IS NOT NULL AND result_json IS NOT NULL) OR
           (state = 'interrupted' AND finished_at IS NOT NULL AND result_json IS NULL))
);
CREATE INDEX room_executions_room_created_idx ON room_executions(room_id,created_at DESC,id);
CREATE UNIQUE INDEX room_executions_one_running_idx ON room_executions(room_id) WHERE state='running';

CREATE TABLE room_execution_events (
    execution_id TEXT NOT NULL REFERENCES room_executions(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    payload_json TEXT NOT NULL,
    PRIMARY KEY (execution_id,position)
);

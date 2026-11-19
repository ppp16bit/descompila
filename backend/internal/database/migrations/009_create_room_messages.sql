-- Messages are an append-only, ordered history. Runtime credentials never enter
-- this table; the manager supplies the canonical participant/account identity.
CREATE TABLE room_messages (
    id TEXT PRIMARY KEY,
    room_id TEXT NOT NULL REFERENCES room_records(id),
    sequence INTEGER NOT NULL CHECK (sequence BETWEEN 1 AND 10000),
    participant_id TEXT NOT NULL CHECK (length(participant_id) > 0),
    participant_name TEXT NOT NULL CHECK (length(participant_name) > 0),
    user_id TEXT REFERENCES users(id),
    client_message_id TEXT NOT NULL CHECK (
        length(client_message_id) BETWEEN 16 AND 64 AND
        client_message_id NOT GLOB '*[^A-Za-z0-9_-]*'
    ),
    text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 4000 AND length(CAST(text AS BLOB)) <= 16384),
    created_at TEXT NOT NULL,
    UNIQUE (room_id,sequence),
    UNIQUE (room_id,participant_id,client_message_id)
);

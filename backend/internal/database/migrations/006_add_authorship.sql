ALTER TABLE attempts ADD COLUMN author_user_id TEXT REFERENCES users(id);
ALTER TABLE attempts ADD COLUMN author_name TEXT
    CHECK ((author_user_id IS NULL AND author_name IS NULL)
        OR (author_user_id IS NOT NULL AND author_name IS NOT NULL AND length(author_name) > 0));

ALTER TABLE attempt_reviews ADD COLUMN reviewer_user_id TEXT REFERENCES users(id);

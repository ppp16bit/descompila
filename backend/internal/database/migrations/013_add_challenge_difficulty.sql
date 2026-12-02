ALTER TABLE challenges ADD COLUMN difficulty TEXT NOT NULL DEFAULT 'easy'
    CHECK (difficulty IN ('easy', 'medium', 'hard'));

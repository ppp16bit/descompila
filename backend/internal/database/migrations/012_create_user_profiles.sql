CREATE TABLE user_profiles (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    display_name TEXT NOT NULL DEFAULT '' CHECK (length(display_name) <= 100),
    description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 280),
    photo BLOB,
    photo_mime TEXT NOT NULL DEFAULT '',
    photo_version TEXT NOT NULL DEFAULT '',
    CHECK (
        (photo IS NULL AND photo_mime = '' AND photo_version = '') OR
        (photo IS NOT NULL AND length(photo) BETWEEN 1 AND 2097152
            AND photo_mime IN ('image/png', 'image/jpeg', 'image/webp') AND photo_version <> '')
    )
);

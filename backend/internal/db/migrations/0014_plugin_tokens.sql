CREATE TABLE IF NOT EXISTS plugin_tokens (
    plugin_id   TEXT PRIMARY KEY,
    plugin_name TEXT NOT NULL DEFAULT '',
    token_hash  TEXT NOT NULL,
    permissions TEXT NOT NULL DEFAULT '',
    addresses   TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
);

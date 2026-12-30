CREATE TABLE IF NOT EXISTS notifications (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    source      TEXT NOT NULL,
    source_name TEXT NOT NULL DEFAULT '',
    key         TEXT NOT NULL DEFAULT '',
    severity    TEXT NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warning', 'critical')),
    title       TEXT NOT NULL,
    message     TEXT NOT NULL DEFAULT '',
    code        TEXT NOT NULL DEFAULT '',
    params      TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL,
    read_at     TEXT,
    resolved_at TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS notifications_open_key
    ON notifications (source, key) WHERE key <> '' AND resolved_at IS NULL;

CREATE TABLE IF NOT EXISTS plugin_tokens (
    plugin_id   TEXT PRIMARY KEY,
    plugin_name TEXT NOT NULL DEFAULT '',
    token_hash  TEXT NOT NULL,
    permissions TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
);

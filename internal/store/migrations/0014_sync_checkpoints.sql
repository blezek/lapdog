-- Keep acknowledgments across capture rebuilds that restore session UUIDs.
CREATE TABLE sync_checkpoints (
    server_origin TEXT NOT NULL,
    driver_id INTEGER NOT NULL,
    session_uuid TEXT NOT NULL,
    content_hash BLOB NOT NULL,
    synced_at TEXT NOT NULL,
    PRIMARY KEY (server_origin, driver_id, session_uuid)
) WITHOUT ROWID;

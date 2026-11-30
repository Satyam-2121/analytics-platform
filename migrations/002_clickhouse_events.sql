CREATE TABLE IF NOT EXISTS default.events (
    event String,
    page String,
    user_id String,
    project_id UInt64,
    timestamp DateTime64(3, 'UTC')
)
ENGINE = MergeTree
ORDER BY (project_id, timestamp);

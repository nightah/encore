-- Phrases that didn't match are grouped from the request log. A fallback or an unanswered question takes its words from the device's request just before it, which this index finds without a scan. A dismissed phrase is hidden from that library's list (0 for the list of every library) until it goes wrong again.

-- +goose Up
CREATE INDEX request_log_device_ts ON request_log (device_id, ts);

CREATE TABLE unmatched_dismissals (
    phrase       TEXT    NOT NULL,
    library_id   INTEGER NOT NULL,
    dismissed_at INTEGER NOT NULL,
    PRIMARY KEY (phrase, library_id)
) STRICT;

-- +goose Down
DROP TABLE unmatched_dismissals;
DROP INDEX request_log_device_ts;

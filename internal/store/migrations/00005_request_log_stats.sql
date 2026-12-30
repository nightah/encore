-- Covers the usage stats' counts per quarter hour, intent, Echo device and outcome, so they read the index instead of each entry's JSON. Leading with simulated skips the deploy smoke test's requests.

-- +goose Up
CREATE INDEX request_log_stats ON request_log (simulated, ts, intent, device_id, outcome);

-- +goose Down
DROP INDEX request_log_stats;

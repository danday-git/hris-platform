-- Core foundation queries (health & metadata)

-- name: PingDatabase :one
SELECT 1::int AS ok, NOW()::timestamptz AS server_time;

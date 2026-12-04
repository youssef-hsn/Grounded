-- name: CreateDevice :one
INSERT INTO devices (name)
VALUES ($1)
RETURNING *;

-- name: GetDevice :one
SELECT * FROM devices
WHERE id = $1;

-- name: ListDevices :many
SELECT * FROM devices
ORDER BY created_at, id
LIMIT $1 OFFSET $2;

-- name: CountDevices :one
SELECT count(*) FROM devices;

-- name: UpdateDevice :one
UPDATE devices
SET name = $1, updated_at = now()
WHERE id = $2
RETURNING *;

-- name: DeleteDevice :exec
DELETE FROM devices
WHERE id = $1;

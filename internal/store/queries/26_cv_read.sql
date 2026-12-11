-- v0-42 CV reading (F12). Holds cv_content.v1 only: the scrubbed content, never the CV text or the contact details.

-- name: UpsertCVContent :exec
INSERT INTO cv_contents (user_id, content_json, schema_version)
VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE
SET content_json = EXCLUDED.content_json,
    schema_version = EXCLUDED.schema_version,
    created_at = now();

-- close_open_native_attestations
UPDATE native_attestations
SET closed_at = now()
WHERE user_id = $1
  AND app_build_id = $2
  AND platform = $3
  AND device_id_sha256 = $4
  AND closed_at IS NULL;

-- create_native_attestation
INSERT INTO native_attestations (
    public_id, user_id, app_build_id, platform, device_id_sha256,
    challenge_hash, issued_at, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, now(), $7);

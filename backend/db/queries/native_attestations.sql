-- close_open_native_attestations
UPDATE native_attestations
SET closed_at = now()
WHERE user_id = $1
  AND native_build_id = $2
  AND native_platform = $3
  AND native_device_id_hash = $4
  AND closed_at IS NULL;

-- create_native_attestation
INSERT INTO native_attestations (
    public_id, user_id, native_build_id, native_platform, native_device_id_hash,
    challenge_hash, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7);

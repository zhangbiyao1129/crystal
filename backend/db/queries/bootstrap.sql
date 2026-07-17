-- idempotent bootstrap query contract
INSERT INTO users (public_id, clerk_user_id, role)
VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789ac4', 'bootstrap-admin', 'admin')
ON CONFLICT (clerk_user_id) DO NOTHING;

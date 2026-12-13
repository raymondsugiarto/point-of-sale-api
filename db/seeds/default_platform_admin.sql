-- Default platform admin for local development.  Login: username `admin` or `admin@brewflow.test`, password `admin`
-- (Platform Console, /platform/login). CHANGE THE PASSWORD before any shared environment.
--
-- Run AFTER `make seed-access` (needs the ROOT role). Idempotent: does nothing when an ADMIN user
-- with this email already exists, or when ROOT has not been seeded.
-- Hash = argon2id of "admin" with the API's default cost (m=65536, t=2, p=1).

WITH root AS (
    SELECT id FROM "role"
    WHERE role = 'ROOT' AND organization_id IS NULL AND deleted_at IS NULL
    LIMIT 1
), new_user AS (
    INSERT INTO "user" (id, organization_id, full_name, email, status, user_type, created_at, updated_at)
    SELECT gen_random_uuid()::text, NULL, 'Platform Admin', 'admin@brewflow.test', 'active', 'ADMIN', now(), now()
    WHERE EXISTS (SELECT 1 FROM root)
      AND NOT EXISTS (
          SELECT 1 FROM "user"
          WHERE user_type = 'ADMIN' AND LOWER(email) = 'admin@brewflow.test' AND deleted_at IS NULL
      )
    RETURNING id
), new_credential AS (
    INSERT INTO user_credential (id, organization_id, user_id, provider, username, password_hash, created_at, updated_at)
    SELECT gen_random_uuid()::text, NULL, id, 'local', login.username,
           '$argon2id$v=19$m=65536,t=2,p=1$xA2bQbOlUDA8uWiB9VTGMw$injHDTz0Hop8utbXXyeR8ZD9V5VhfjhUj4OYRxWo7ZA',
           now(), now()
    FROM new_user, (VALUES ('admin'), ('admin@brewflow.test')) AS login(username)
    RETURNING user_id
)
INSERT INTO user_role (id, organization_id, user_id, role_id, created_at, updated_at)
SELECT gen_random_uuid()::text, NULL, new_user.id, root.id, now(), now()
FROM new_user, root;

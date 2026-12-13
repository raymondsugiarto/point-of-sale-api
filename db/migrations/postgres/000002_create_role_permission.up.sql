-- ============================================================================
-- Migration 000002 — role, permission, role_permission, user_role
-- ============================================================================
-- Role-based access (same model as the reference project):
--   * role             a named role; organization_id NULL = platform role
--                      (ROOT), otherwise a role inside that organization
--                      (ADMIN, DRIVER). role_id_parent builds the hierarchy.
--   * permission       master catalogue of codes ("module.action"), with a
--                      scope: platform (platform console) | organization.
--   * role_permission  which permissions a role grants (n:m).
--   * user_role        which roles a user holds (n:m).
--
-- Data (ROOT, the permission catalogue) is NOT inserted here: DML in a
-- migration needs the project owner's approval (database-standards §2.3).
-- It is created by `make seed-access` (cmd/seed), which is idempotent.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "role" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    role                 VARCHAR(36),                 -- ROOT | ADMIN | DRIVER
    role_id_parent       VARCHAR(36),
    status               VARCHAR(32),                 -- active | inactive
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "permission" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    code                 VARCHAR(255),
    module               VARCHAR(255),
    action               VARCHAR(255),
    scope                VARCHAR(32),                 -- platform | organization
    status               VARCHAR(32),                 -- active | inactive
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "role_permission" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    role_id              VARCHAR(36),
    permission_id        VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "user_role" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    user_id              VARCHAR(36),
    role_id              VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

-- ============================================================================
-- Migration 000001 — organization, user, user_credential
-- ============================================================================
-- Identity model (see docs/PRD.md §3.1):
--   * organization     a merchant / tenant. `origin` is its own domain
--                      (white-label login and the customer QR URL).
--   * user             every person with an account.
--                      user_type ADMIN   = platform user (organization_id NULL)
--                      user_type COMPANY = organization user (organization_id set):
--                      Admin Organisasi, Driver and Customer. Which one is told
--                      apart by role and by the `driver` / `customer` tables.
--   * user_credential  local login (username = email or phone, argon2id hash).
--                      Customers have no credential.
--
-- Dumb store per `docs/database-standards.md` §1.4: no NOT NULL, CHECK,
-- UNIQUE, DEFAULT, FOREIGN KEY or INDEX. Allowed values and uniqueness
-- (origin, email, phone) are enforced in the Go service layer.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "organization" (
    id                   VARCHAR(36) PRIMARY KEY,
    code                 VARCHAR(100),
    name                 VARCHAR(255),
    origin               VARCHAR(255),                -- own domain, lowercase host
    timezone             VARCHAR(64),                 -- IANA name, e.g. Asia/Jakarta
    status               VARCHAR(32),                 -- active | inactive
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "user" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),                 -- NULL = platform user
    full_name            VARCHAR(255),
    email                VARCHAR(320),
    phone_number         VARCHAR(32),
    phone_verified_at    TIMESTAMPTZ,
    status               VARCHAR(32),                 -- active | suspended
    user_type            VARCHAR(32),                 -- ADMIN | COMPANY
    last_login_at        TIMESTAMPTZ,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "user_credential" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    user_id              VARCHAR(36),
    provider             VARCHAR(64),                 -- local
    provider_subject     VARCHAR(255),
    username             VARCHAR(255),                -- email, or phone in 08… form
    password_hash        VARCHAR(255),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

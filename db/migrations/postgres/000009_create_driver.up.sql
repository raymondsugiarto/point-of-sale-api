-- ============================================================================
-- Migration 000009 — driver
-- ============================================================================
-- Driver profile of a staff user holding the DRIVER role (PRD §5.2). The identity (name, phone,
-- login) lives in `user`; this row adds what only a driver has.
--   * qr_token       random, unguessable token in the driver's QR link /d/<qr_token>; the organization
--                    can regenerate it (the old token stops working at once).
--   * qr_rotated_at  when the token was last (re)generated.
--   * display_name   name shown to customers; empty = use the user's full name.
--   * is_active      false = the driver cannot sign in and takes no new orders.
--
-- Dumb store per docs/database-standards.md: no constraints. One driver per user and a globally
-- unique qr_token are checked by the Go service inside a locked transaction.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "driver" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    user_id              VARCHAR(36),
    qr_token             VARCHAR(64),
    qr_rotated_at        TIMESTAMPTZ,
    display_name         VARCHAR(100),
    is_active            BOOLEAN,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

-- ============================================================================
-- Migration 000008 — customer
-- ============================================================================
-- Loyalty profile of a customer of one organization (PRD §5.2). The identity (name, WhatsApp
-- number in E.164) lives in `user`; a customer is a COMPANY user with no credential and no role.
--   * points_balance  cache of the point mutations (whole points); starts at 0.
--
-- Dumb store per docs/database-standards.md: no constraints. One customer per user and one user
-- per (organization, phone number) are checked by the Go service inside a locked transaction.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "customer" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    user_id              VARCHAR(36),
    points_balance       BIGINT,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

-- ============================================================================
-- Migration 000004 — item_category, item
-- ============================================================================
-- The organization's catalogue (PRD 5.1):
--   * item_category  groups items (Kopi, Non-kopi, Makanan, ...). One per organization and name.
--   * item           something the organization sells. price / cost_price / commission are whole
--                    rupiah per unit; commission is what the driver earns per unit sold.
--                    parent_id points at the item this one is a variant of (one level deep).
--                    code is the organization's own short code (optional).
-- Dumb store per docs/database-standards.md: no constraints; uniqueness (category name, item code),
-- the category / parent references and "one level deep" live in the Go service.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "item_category" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    name                 VARCHAR(255),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "item" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    category_id          VARCHAR(36),
    parent_id            VARCHAR(36),
    code                 VARCHAR(100),
    name                 VARCHAR(255),
    price                BIGINT,
    cost_price           BIGINT,
    commission           BIGINT,
    is_active            BOOLEAN,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

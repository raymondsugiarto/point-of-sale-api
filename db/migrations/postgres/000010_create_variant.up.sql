-- ============================================================================
-- Migration 000010 — variant, item_variant, order_item variant snapshot
-- ============================================================================
-- A carried item can be sold in several flavours (matcha → strawberry, caramel, …).
--   * variant       master list of flavours of one organization; shared by any number of items.
--     - is_active   false = no longer offered when recording a sale.
--   * item_variant  link: which variants one item is sold in (an item has n variants, a variant
--                   belongs to n items). Stock is still carried per item; the variant only says
--                   what was sold.
--   * order_item    gains the variant sold on the line (id + name snapshot); empty for an item
--                   without variants and for lines recorded before this migration.
--
-- Dumb store per docs/database-standards.md: no constraints. Variant names are unique per
-- organization, a link appears once, and both sides must exist: all checked by the Go service
-- inside a locked transaction.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "variant" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    name                 VARCHAR(255),
    is_active            BOOLEAN,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "item_variant" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    item_id              VARCHAR(36),
    variant_id           VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

ALTER TABLE "order_item" ADD COLUMN IF NOT EXISTS variant_id   VARCHAR(36);
ALTER TABLE "order_item" ADD COLUMN IF NOT EXISTS variant_name VARCHAR(255);

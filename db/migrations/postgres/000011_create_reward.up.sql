-- ============================================================================
-- Migration 000011 — reward, reward_redemption, point_mutation
-- ============================================================================
-- Rewards a customer can buy with points (PRD §5.2).
--   * reward             master list per organization. A reward is an optional free item
--                        (item_id + item_qty) that costs points_cost points.
--     - stock            units left; NULL = unlimited. Lowered by one on every redemption.
--     - is_active        false = hidden from customers.
--   * reward_redemption  one redemption by a customer: points are spent at once, the item is
--                        handed over by the driver. name, item and cost are snapshots of the
--                        reward at that moment; code is shown to the driver (RDM-YYYYMMDD-NNNN).
--   * point_mutation     ledger of every change of customer.points_balance: points is signed
--                        (negative = spent), balance_after the balance once applied.
--
-- Dumb store per docs/database-standards.md: no constraints. The balance, stock and name rules
-- are checked by the Go service inside a transaction holding the organization lock.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "reward" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    name                 VARCHAR(255),
    description          VARCHAR(500),
    item_id              VARCHAR(36),
    item_qty             INTEGER,
    points_cost          BIGINT,
    stock                INTEGER,
    is_active            BOOLEAN,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "reward_redemption" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    code                 VARCHAR(32),
    customer_id          VARCHAR(36),
    reward_id            VARCHAR(36),
    reward_name          VARCHAR(255),
    item_id              VARCHAR(36),
    item_name            VARCHAR(255),
    item_qty             INTEGER,
    points_spent         BIGINT,
    status               VARCHAR(16),                 -- REDEEMED (handed-over states come later)
    redeemed_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "point_mutation" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    customer_id          VARCHAR(36),
    type                 VARCHAR(16),                 -- REDEEM (EARN, REFUND, ADJUST come later)
    points               BIGINT,
    balance_after        BIGINT,
    ref_type             VARCHAR(32),
    ref_id               VARCHAR(36),
    note                 VARCHAR(255),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

-- ============================================================================
-- Migration 000006 — order, order_item, order_payment
-- ============================================================================
-- The single source of truth for sales (PRD 5.1). What a driver sold is derived from order_item;
-- stock_session_item only holds what was carried.
--   * order          one sale. source DRIVER = a walk-in sale keyed in by the driver (status
--                    COMPLETED at once); customer orders (source CUSTOMER) arrive in a later migration.
--     - stock_session_id  the driver's open session that served it.
--     - customer_id       NULL for a plain walk-in; set when the sale earned points for a customer.
--     - code              human-readable ORD-YYYYMMDD-NNNN, numbered per organization in Go.
--     - total_amount / total_cost / total_commission  sums of the lines, kept for reports.
--   * order_item     one line; item_name, price, cost_price, commission are snapshots of the item at
--                    the time of sale. subtotal = price * qty.
--   * order_payment  how it was paid (CASH | QRIS), paid at the moment of the sale for walk-ins.
-- Dumb store per docs/database-standards.md: no constraints; the rules live in the Go service.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "order" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    code                 VARCHAR(32),
    source               VARCHAR(16),                 -- DRIVER | CUSTOMER
    status               VARCHAR(16),                 -- COMPLETED (customer statuses come later)
    driver_id            VARCHAR(36),
    stock_session_id     VARCHAR(36),
    customer_id          VARCHAR(36),
    total_amount         BIGINT,
    total_cost           BIGINT,
    total_commission     BIGINT,
    ordered_at           TIMESTAMPTZ,
    notes                TEXT,
    created_by           VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "order_item" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    order_id             VARCHAR(36),
    item_id              VARCHAR(36),
    item_name            VARCHAR(255),
    qty                  INTEGER,
    price                BIGINT,
    cost_price           BIGINT,
    commission           BIGINT,
    subtotal             BIGINT,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "order_payment" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    order_id             VARCHAR(36),
    method               VARCHAR(16),                 -- CASH | QRIS
    amount               BIGINT,
    paid_at              TIMESTAMPTZ,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

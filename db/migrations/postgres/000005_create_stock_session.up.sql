-- ============================================================================
-- Migration 000005 — stock_session, stock_session_item
-- ============================================================================
-- A driver's working day (PRD 5.1). stock_session_item holds ONLY what the driver carried:
--   * out_qty / return_qty  taken out in the morning / brought back at close.
--   * price, cost_price, commission, item_name  snapshots of the item when the session started,
--                           so later price changes do not rewrite history.
-- What was sold is NOT stored here: it is derived from order_item (a later migration).
--   * driver_id    the user (role DRIVER) who works the session.
--   * session_date calendar date of the shift in the organization's time zone.
--   * status       OPEN | CLOSED; a driver has at most one OPEN session (enforced in Go).
-- Dumb store per docs/database-standards.md: no constraints; the rules live in the Go service.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "stock_session" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    driver_id            VARCHAR(36),
    session_date         DATE,
    status               VARCHAR(16),
    opened_at            TIMESTAMPTZ,
    closed_at            TIMESTAMPTZ,
    notes                TEXT,
    created_by           VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "stock_session_item" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    stock_session_id     VARCHAR(36),
    item_id              VARCHAR(36),
    item_name            VARCHAR(255),
    out_qty              INTEGER,
    return_qty           INTEGER,
    price                BIGINT,
    cost_price           BIGINT,
    commission           BIGINT,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

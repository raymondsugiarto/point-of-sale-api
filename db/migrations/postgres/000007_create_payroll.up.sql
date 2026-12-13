-- ============================================================================
-- Migration 000007 — salary_component, payroll, payroll_session
-- ============================================================================
-- Driver pay (PRD FR-D4 / payroll). Pay is DERIVED from closed stock sessions and their orders;
-- only the master rules and the payroll runs that were saved are stored.
--   * salary_component  per-organization pay rules for one closed session:
--       MEAL_ALLOWANCE  flat amount per session (minimum_target = 0).
--       BONUS_TARGET    amount paid when the session sold at least minimum_target units; the
--                       highest tier the session reaches applies.
--     (Commission needs no rule: it is order_item.commission * qty, a snapshot taken at sale time.)
--   * payroll           one saved run for one driver over [date_from, date_to]: the totals, how much
--                       was paid out so far (paid_amount) and what is left (remaining_amount).
--   * payroll_session   the closed sessions a run covered, with the figures it used. A session is
--                       paid at most once: the service rejects a session already in a run.
-- Money is whole rupiah (BIGINT). Dumb store per docs/database-standards.md: no constraints; the rules
-- live in the Go service.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "salary_component" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    component_type       VARCHAR(32),                 -- MEAL_ALLOWANCE | BONUS_TARGET
    minimum_target       INTEGER,
    amount               BIGINT,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "payroll" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    driver_id            VARCHAR(36),
    date_from            DATE,
    date_to              DATE,
    session_count        INTEGER,
    total_sold_qty       INTEGER,
    total_commission     BIGINT,
    total_meal_allowance BIGINT,
    total_bonus_target   BIGINT,
    total_salary         BIGINT,
    paid_amount          BIGINT,
    remaining_amount     BIGINT,
    notes                TEXT,
    created_by           VARCHAR(36),
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "payroll_session" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    payroll_id           VARCHAR(36),
    stock_session_id     VARCHAR(36),
    session_date         DATE,
    sold_qty             INTEGER,
    commission           BIGINT,
    meal_allowance       BIGINT,
    bonus_target         BIGINT,
    total                BIGINT,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

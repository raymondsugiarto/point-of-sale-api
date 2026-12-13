-- ============================================================================
-- Migration 000012 — stock_session.reported_amount
-- ============================================================================
-- At Close Shift the driver reports the sales money they hold, to be compared with what the
-- orders of the session add up to.
--   * reported_amount  whole rupiah the driver reported when closing; NULL while open or when
--                      none was reported. The expected amount is derived from the session's
--                      orders, never stored.
-- ============================================================================

ALTER TABLE "stock_session" ADD COLUMN IF NOT EXISTS reported_amount BIGINT;

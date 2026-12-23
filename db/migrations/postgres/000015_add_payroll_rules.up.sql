-- ============================================================================
-- Migration 000015 — payroll rules: hours, attendance, overtime, tiered commission
-- ============================================================================
-- Extends driver pay (000007). Pay is still DERIVED from closed sessions and their orders.
--   * salary_component.min_cups   cups a session must sell for the rule to pay (MEAL_ALLOWANCE,
--                                 ATTENDANCE_BONUS), or cups sold during overtime (OVERTIME_BONUS).
--   * salary_component.min_hours  hours worked (closed_at - opened_at) the rule requires.
--     New component_type values: ATTENDANCE_BONUS, OVERTIME_BONUS (amount per overtime block).
--   * item_variant.commission     the driver's rupiah per cup for this item in this variant; NULL =
--                                 the item's own commission. The rate is snapshotted on order_item.
--   * payroll_setting             per-organization shared values: daily_target (cups), commission_start_cup (first cup of a session that earns commission), the hour
--                                 overtime starts after opening (overtime_after_hours) and the
--                                 length of one paid overtime block (overtime_block_hours).
--   * payroll.total_attendance_bonus / total_overtime_bonus and payroll_session.attendance_bonus /
--     overtime_bonus / worked_minutes / overtime_qty  the frozen figures of a saved run.
-- Money is whole rupiah (BIGINT). Dumb store per docs/database-standards.md.
-- ============================================================================

ALTER TABLE "salary_component" ADD COLUMN IF NOT EXISTS min_cups INTEGER;
ALTER TABLE "salary_component" ADD COLUMN IF NOT EXISTS min_hours INTEGER;

CREATE TABLE IF NOT EXISTS "payroll_setting" (
    id                   VARCHAR(36) PRIMARY KEY,
    organization_id      VARCHAR(36),
    daily_target         INTEGER,
    commission_start_cup INTEGER,
    overtime_after_hours INTEGER,
    overtime_block_hours INTEGER,
    created_at           TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ,
    deleted_at           TIMESTAMPTZ
);

ALTER TABLE "payroll" ADD COLUMN IF NOT EXISTS total_attendance_bonus BIGINT;
ALTER TABLE "payroll" ADD COLUMN IF NOT EXISTS total_overtime_bonus BIGINT;

ALTER TABLE "payroll_session" ADD COLUMN IF NOT EXISTS attendance_bonus BIGINT;
ALTER TABLE "payroll_session" ADD COLUMN IF NOT EXISTS overtime_bonus BIGINT;
ALTER TABLE "payroll_session" ADD COLUMN IF NOT EXISTS worked_minutes INTEGER;
ALTER TABLE "payroll_session" ADD COLUMN IF NOT EXISTS overtime_qty INTEGER;

ALTER TABLE "item_variant" ADD COLUMN IF NOT EXISTS commission BIGINT;

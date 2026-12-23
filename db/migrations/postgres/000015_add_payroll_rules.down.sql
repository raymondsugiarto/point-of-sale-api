-- Rolls back 000015: drops only what its own up.sql created.
ALTER TABLE "item_variant" DROP COLUMN IF EXISTS commission;
ALTER TABLE "payroll_session" DROP COLUMN IF EXISTS overtime_qty;
ALTER TABLE "payroll_session" DROP COLUMN IF EXISTS worked_minutes;
ALTER TABLE "payroll_session" DROP COLUMN IF EXISTS overtime_bonus;
ALTER TABLE "payroll_session" DROP COLUMN IF EXISTS attendance_bonus;
ALTER TABLE "payroll" DROP COLUMN IF EXISTS total_overtime_bonus;
ALTER TABLE "payroll" DROP COLUMN IF EXISTS total_attendance_bonus;
DROP TABLE IF EXISTS "payroll_setting";
ALTER TABLE "salary_component" DROP COLUMN IF EXISTS min_hours;
ALTER TABLE "salary_component" DROP COLUMN IF EXISTS min_cups;

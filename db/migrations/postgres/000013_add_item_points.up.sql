-- ============================================================================
-- Migration 000013 — points earned by selling an item
-- ============================================================================
-- Every unit of an item sold to a registered customer earns points, set per item by the admin.
--   * item.points_earned   points one unit earns; NULL or 0 = the item earns none.
--   * order_item.points    points the line earns (points_earned * qty at the time of the order).
--   * order.total_points   sum of its lines' points.
--   * order.picked_up_at   when a customer's order was handed over and paid; its points are
--                          credited to the customer at that moment (point_mutation type EARN).
-- ============================================================================

ALTER TABLE "item" ADD COLUMN IF NOT EXISTS points_earned INTEGER;
ALTER TABLE "order_item" ADD COLUMN IF NOT EXISTS points INTEGER;
ALTER TABLE "order" ADD COLUMN IF NOT EXISTS total_points BIGINT;
ALTER TABLE "order" ADD COLUMN IF NOT EXISTS picked_up_at TIMESTAMPTZ;

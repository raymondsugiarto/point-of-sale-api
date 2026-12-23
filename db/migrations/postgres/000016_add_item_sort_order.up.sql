-- ============================================================================
-- Migration 000016 — manual item order
-- ============================================================================
--   * item.sort_order  position of the item in the organization's catalogue (1 = first).
--                      Set by the app: new items go last, PUT /items/order rewrites it.
-- Existing items are numbered by 000017.
-- ============================================================================

ALTER TABLE "item" ADD COLUMN IF NOT EXISTS sort_order INTEGER;

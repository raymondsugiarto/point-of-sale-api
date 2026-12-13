-- ============================================================================
-- Migration 000014 — extra price of a variant on one item
-- ============================================================================
-- An item can charge more for some flavours (strawberry +3000). The surcharge belongs to the link,
-- not the shared variant master, because the same variant costs differently on different items.
--   * item_variant.extra_price   whole rupiah added to the item's price per unit; NULL or 0 = none.
-- The order line snapshots the unit price including this amount (order_item.price), so no column
-- is added there.
-- ============================================================================

ALTER TABLE "item_variant" ADD COLUMN IF NOT EXISTS extra_price BIGINT;

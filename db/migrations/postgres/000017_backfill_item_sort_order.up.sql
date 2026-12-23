-- ============================================================================
-- Migration 000017 — backfill item.sort_order (see 000016)
-- ============================================================================
-- Numbers the live items 1..n per organization by their current order (name, id).
-- ============================================================================

UPDATE "item" i SET sort_order = r.n
FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY organization_id ORDER BY name ASC, id ASC) AS n
    FROM "item"
    WHERE deleted_at IS NULL
) r
WHERE i.id = r.id;

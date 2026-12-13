-- ============================================================================
-- Migration 000003 — activity_log (audit trail of organization users)
-- ============================================================================
--   * action        "<entity>.<verb>", e.g. point_config.update
--   * entity_type   point_config | reward | customer | ...
--   * entity_id     id of the changed row
--   * entity_label  human label at the time
--   * changes       JSON array of {field, before, after} (display values)
-- Dumb store per docs/database-standards.md §1.4: no FKs, no indexes.
-- ============================================================================

CREATE TABLE IF NOT EXISTS "activity_log" (
    id                            VARCHAR(36) PRIMARY KEY,
    organization_id               VARCHAR(36),
    user_id                       VARCHAR(36),
    action                        VARCHAR(64),
    entity_type                   VARCHAR(64),
    entity_id                     VARCHAR(36),
    entity_label                  VARCHAR(255),
    changes                       TEXT,
    created_at                    TIMESTAMPTZ,
    updated_at                    TIMESTAMPTZ,
    deleted_at                    TIMESTAMPTZ
);

package activitylog

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module.
//
//	GET /api/v1/activity-logs   page of the organization's log, newest first
//	                            (?page=&page_size=&user_id=&action=&entity_id=&search=&date_from=&date_to=);
//	                            ?view=users lists the users that appear in the log
//
// Admin Console route (organization users); needs activity_log.read.
func (h *Handler) RegisterRoutes(r fiber.Router) {
	r.Get("/activity-logs", h.guard.Organization("activity_log.read"), h.list)
}

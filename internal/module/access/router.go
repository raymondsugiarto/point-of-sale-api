package access

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Every route is a
// Platform Console route (platform ADMIN users); the guard names the permission it needs.
//
//	GET    /api/v1/permissions               master catalogue (?search=&scope=)
//	POST   /api/v1/permissions               add a code
//	PATCH  /api/v1/permissions/:id           (de)activate
//	GET    /api/v1/roles                     roles (?scope=&organization_id=&search=)
//	POST   /api/v1/roles                     create a platform role
//	GET    /api/v1/roles/:id                 role with its permission ids
//	PATCH  /api/v1/roles/:id                 rename / re-parent / status
//	DELETE /api/v1/roles/:id                 delete an unused role (soft)
//	PUT    /api/v1/roles/:id/permissions     set the role's permissions
//	GET    /api/v1/users                     users with roles (?page=&page_size=&search=&user_type=)
//	PUT    /api/v1/users/:id/roles           set a user's roles
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := h.guard
	r.Get("/permissions", g.Platform("permission.manage", "role.manage"), h.listPermissions)
	r.Post("/permissions", g.Platform("permission.manage"), h.createPermission)
	r.Patch("/permissions/:id", g.Platform("permission.manage"), h.updatePermission)

	r.Get("/roles", g.Platform("role.manage", "user_role.manage"), h.listRoles)
	r.Post("/roles", g.Platform("role.manage"), h.createRole)
	r.Get("/roles/:id", g.Platform("role.manage"), h.getRole)
	r.Patch("/roles/:id", g.Platform("role.manage"), h.updateRole)
	r.Delete("/roles/:id", g.Platform("role.manage"), h.deleteRole)
	r.Put("/roles/:id/permissions", g.Platform("role.manage"), h.setRolePermissions)

	r.Get("/users", g.Platform("user_role.manage"), h.listUsers)
	r.Put("/users/:id/roles", g.Platform("user_role.manage"), h.setUserRoles)
}

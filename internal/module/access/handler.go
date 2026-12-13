package access

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves the Platform Console's access-control endpoints. Routes are registered in router.go.
type Handler struct {
	svc   *Service
	guard *Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, guard *Guard) *Handler {
	return &Handler{svc: svc, guard: guard}
}

func pathID(c fiber.Ctx) (string, error) {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return "", apperror.BadRequest("id must be a valid UUID")
	}
	return id, nil
}

func (h *Handler) listPermissions(c fiber.Ctx) error {
	var in ListPermissionsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	rows, err := h.svc.ListPermissions(c.Context(), PermissionFilter{Search: in.Search, Scope: in.Scope})
	if err != nil {
		return err
	}
	out := make([]PermissionOutput, 0, len(rows))
	for i := range rows {
		out = append(out, toPermissionOutput(&rows[i].Permission, rows[i].RoleCount))
	}
	return response.OK(c, pagination.NewAll(out))
}

func (h *Handler) createPermission(c fiber.Ctx) error {
	var in CreatePermissionInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	p, err := h.svc.CreatePermission(c.Context(), in.Code, in.Scope)
	if err != nil {
		return err
	}
	return response.Created(c, toPermissionOutput(p, 1))
}

func (h *Handler) updatePermission(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in UpdatePermissionInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	p, err := h.svc.SetPermissionStatus(c.Context(), id, in.Status)
	if err != nil {
		return err
	}
	return response.OK(c, toPermissionOutput(p, 0))
}

func (h *Handler) listRoles(c fiber.Ctx) error {
	var in ListRolesInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	rows, err := h.svc.ListRoles(c.Context(), RoleFilter{Scope: in.Scope, OrganizationID: in.OrganizationID, Search: in.Search})
	if err != nil {
		return err
	}
	out := make([]RoleOutput, 0, len(rows))
	for i := range rows {
		out = append(out, toRoleOutput(&rows[i]))
	}
	return response.OK(c, pagination.NewAll(out))
}

func (h *Handler) getRole(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	d, err := h.svc.GetRole(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, toRoleDetailOutput(d))
}

func (h *Handler) createRole(c fiber.Ctx) error {
	var in CreateRoleInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	d, err := h.svc.CreateRole(c.Context(), in.Name, in.ParentID)
	if err != nil {
		return err
	}
	return response.Created(c, toRoleDetailOutput(d))
}

func (h *Handler) updateRole(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in UpdateRoleInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	d, err := h.svc.UpdateRole(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, toRoleDetailOutput(d))
}

func (h *Handler) deleteRole(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteRole(c.Context(), id); err != nil {
		return err
	}
	return response.Message(c, "role deleted")
}

func (h *Handler) setRolePermissions(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in SetRolePermissionsInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	d, err := h.svc.SetRolePermissions(c.Context(), id, in.PermissionIDs)
	if err != nil {
		return err
	}
	return response.OK(c, toRoleDetailOutput(d))
}

func (h *Handler) listUsers(c fiber.Ctx) error {
	var in ListUsersInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	in.Normalize()
	p, err := h.svc.ListUsers(c.Context(), UserFilter{Search: in.Search, UserType: in.UserType}, in.PageSize, in.Offset())
	if err != nil {
		return err
	}
	items := make([]UserOutput, 0, len(p.Items))
	for i := range p.Items {
		items = append(items, toUserOutput(&p.Items[i]))
	}
	return response.OK(c, pagination.NewList(items, in.Input, p.Total))
}

func (h *Handler) setUserRoles(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in SetUserRolesInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	u, err := h.svc.SetUserRoles(c.Context(), authn.UserID(c), id, in.RoleIDs)
	if err != nil {
		return err
	}
	return response.OK(c, toUserOutput(u))
}

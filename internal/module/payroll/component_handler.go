package payroll

import (
	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

func (h *Handler) listComponents(c fiber.Ctx) error {
	var in ListSalaryComponentsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	out, err := h.svc.ListComponents(c.Context(), authn.OrganizationID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) createComponent(c fiber.Ctx) error {
	var in CreateSalaryComponentInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.CreateComponent(c.Context(), authn.OrganizationID(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Handler) updateComponent(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in UpdateSalaryComponentInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.UpdateComponent(c.Context(), authn.OrganizationID(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) deleteComponent(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteComponent(c.Context(), authn.OrganizationID(c), id); err != nil {
		return err
	}
	return response.Message(c, "salary component deleted")
}

func (h *Handler) getSetting(c fiber.Ctx) error {
	out, err := h.svc.GetSetting(c.Context(), authn.OrganizationID(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) saveSetting(c fiber.Ctx) error {
	var in UpdateSettingInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.SaveSetting(c.Context(), authn.OrganizationID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

package variant

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateVariantInput is the body of POST /variants.
type CreateVariantInput struct {
	Name     string `json:"name" validate:"required,max=255"`
	IsActive *bool  `json:"is_active"`
}

// UpdateVariantInput is the body of PATCH /variants/:id (pointer = "not sent").
type UpdateVariantInput struct {
	Name     *string `json:"name" validate:"omitempty,max=255"`
	IsActive *bool   `json:"is_active"`
}

// ListVariantsInput is the query of GET /variants: ?page=&page_size=&search=&is_active=
type ListVariantsInput struct {
	pagination.Input
	Search   string `query:"search"    validate:"omitempty,max=100"`
	IsActive *bool  `query:"is_active"`
}

// VariantOutput is a variant as returned in "data".
type VariantOutput struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	IsActive  bool       `json:"is_active"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func toVariantOutput(v Variant) VariantOutput {
	return VariantOutput{ID: v.ID, Name: v.Name, IsActive: v.IsActive, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}
}

func toVariantOutputs(vs []Variant) []VariantOutput {
	out := make([]VariantOutput, 0, len(vs))
	for _, v := range vs {
		out = append(out, toVariantOutput(v))
	}
	return out
}

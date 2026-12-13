package itemcategory

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateItemCategoryInput is the body of POST /item-categories.
type CreateItemCategoryInput struct {
	Name string `json:"name" validate:"required,max=255"`
}

// UpdateItemCategoryInput is the body of PATCH /item-categories/:id (pointer = "not sent").
type UpdateItemCategoryInput struct {
	Name *string `json:"name" validate:"omitempty,max=255"`
}

// ListItemCategoriesInput is the query of GET /item-categories: ?page=&page_size=&search=
type ListItemCategoriesInput struct {
	pagination.Input
	Search string `query:"search" validate:"omitempty,max=100"`
}

// ItemCategoryOutput is a category as returned in "data".
type ItemCategoryOutput struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func toItemCategoryOutput(c ItemCategory) ItemCategoryOutput {
	return ItemCategoryOutput{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func toItemCategoryOutputs(cs []ItemCategory) []ItemCategoryOutput {
	out := make([]ItemCategoryOutput, 0, len(cs))
	for _, c := range cs {
		out = append(out, toItemCategoryOutput(c))
	}
	return out
}

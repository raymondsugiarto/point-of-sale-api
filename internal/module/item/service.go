package item

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/activitylog"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Service holds the catalogue rules. Every method works inside one organization (the caller's);
// actorID is the signed-in user, recorded in the audit log.
type Service struct {
	repo Repository
	now  func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func fieldError(field, msg string) error {
	return apperror.Validation([]apperror.ErrorDetail{{Field: field, Message: msg}})
}

func normalizeName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return "", fieldError("name", "is required")
	}
	if len(name) > 255 {
		return "", fieldError("name", "must be at most 255")
	}
	return name, nil
}

// List returns one page of items by name, optionally filtered.
func (s *Service) List(ctx context.Context, organizationID string, in ListItemsInput) (pagination.ListOutput[ItemOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: strings.TrimSpace(in.Search), CategoryID: in.CategoryID,
		IsActive: in.IsActive, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[ItemOutput]{}, mapRepoErr(err)
	}
	return pagination.NewList(toItemOutputs(rows), in.Input, total), nil
}

// Get returns one item, or a 404 error.
func (s *Service) Get(ctx context.Context, organizationID, id string) (ItemOutput, error) {
	r, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return ItemOutput{}, mapRepoErr(err)
	}
	return toItemOutput(r), nil
}

// Create adds an item (active unless is_active is false). The code must be unused (409) and the
// category and parent must exist in the organization (422).
func (s *Service) Create(ctx context.Context, organizationID, actorID string, in CreateItemInput) (ItemOutput, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return ItemOutput{}, err
	}
	now := s.now()
	it := Item{
		ID: uuid.NewString(), OrganizationID: organizationID, CategoryID: in.CategoryID, ParentID: in.ParentID,
		Code: strings.TrimSpace(in.Code), Name: name, Price: in.Price, CostPrice: in.CostPrice,
		Commission: in.Commission, PointsEarned: in.PointsEarned, IsActive: in.IsActive == nil || *in.IsActive, CreatedAt: &now, UpdatedAt: &now,
	}
	entry := activitylog.Entry{
		OrganizationID: organizationID, UserID: actorID, Action: activitylog.ActionItemCreate,
		EntityType: activitylog.EntityItem, EntityID: it.ID, EntityLabel: it.Name,
	}
	if err := s.repo.Create(ctx, it, dedupe(in.Variants), entry); err != nil {
		return ItemOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, it.ID)
}

// Update changes only the fields set in in (PATCH semantics) and logs what changed.
func (s *Service) Update(ctx context.Context, organizationID, actorID, id string, in UpdateItemInput) (ItemOutput, error) {
	cur, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return ItemOutput{}, mapRepoErr(err)
	}
	it, before := cur.Item, cur.Item
	if in.CategoryID != nil {
		it.CategoryID = *in.CategoryID
	}
	if in.ParentID != nil {
		it.ParentID = *in.ParentID
	}
	if in.Code != nil {
		it.Code = strings.TrimSpace(*in.Code)
	}
	if in.Name != nil {
		if it.Name, err = normalizeName(*in.Name); err != nil {
			return ItemOutput{}, err
		}
	}
	if in.Price != nil {
		it.Price = *in.Price
	}
	if in.CostPrice != nil {
		it.CostPrice = *in.CostPrice
	}
	if in.Commission != nil {
		it.Commission = *in.Commission
	}
	if in.PointsEarned != nil {
		it.PointsEarned = *in.PointsEarned
	}
	if in.IsActive != nil {
		it.IsActive = *in.IsActive
	}
	now := s.now()
	it.UpdatedAt = &now

	entry := activitylog.Entry{
		OrganizationID: organizationID, UserID: actorID, Action: activitylog.ActionItemUpdate,
		EntityType: activitylog.EntityItem, EntityID: it.ID, EntityLabel: it.Name, Changes: diff(before, it),
	}
	var variants []ItemVariantInput
	if in.Variants != nil {
		variants = dedupe(*in.Variants)
		if variants == nil {
			variants = []ItemVariantInput{} // sent but empty: remove every variant
		}
	}
	if err := s.repo.Update(ctx, it, variants, entry); err != nil {
		return ItemOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, id)
}

// Reorder sets the manual order of the catalogue: the listed items come first, in that order, the
// rest follow in their current order. Repeated ids (422) and ids that are not items of the
// organization (422) are rejected.
func (s *Service) Reorder(ctx context.Context, organizationID string, in ReorderItemsInput) (ReorderItemsOutput, error) {
	seen := make(map[string]bool, len(in.ItemIDs))
	for _, id := range in.ItemIDs {
		if seen[id] {
			return ReorderItemsOutput{}, fieldError("item_ids", "must not repeat an item")
		}
		seen[id] = true
	}
	ids, err := s.repo.Reorder(ctx, organizationID, in.ItemIDs, s.now())
	if errors.Is(err, ErrNotFound) {
		return ReorderItemsOutput{}, fieldError("item_ids", "must be items of this organization")
	}
	if err != nil {
		return ReorderItemsOutput{}, mapRepoErr(err)
	}
	return ReorderItemsOutput{ItemIDs: ids}, nil
}

// Delete removes an item (soft). An item that still has variants cannot be deleted (409).
func (s *Service) Delete(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.Delete(ctx, organizationID, id, s.now()))
}

// diff lists the audit-log changes between two versions of an item, as display values.
func diff(a, b Item) []activitylog.Change {
	var out []activitylog.Change
	add := func(field, before, after string) {
		if before != after {
			out = append(out, activitylog.Change{Field: field, Before: before, After: after})
		}
	}
	money := func(v int64) string { return strconv.FormatInt(v, 10) }
	add("name", a.Name, b.Name)
	add("code", a.Code, b.Code)
	add("price", money(a.Price), money(b.Price))
	add("cost_price", money(a.CostPrice), money(b.CostPrice))
	add("commission", money(a.Commission), money(b.Commission))
	add("points_earned", strconv.Itoa(a.PointsEarned), strconv.Itoa(b.PointsEarned))
	add("is_active", strconv.FormatBool(a.IsActive), strconv.FormatBool(b.IsActive))
	add("category_id", a.CategoryID, b.CategoryID)
	add("parent_id", a.ParentID, b.ParentID)
	return out
}

// dedupe drops repeated variants (the first extra price wins), keeping the order; nil when there
// are none.
func dedupe(in []ItemVariantInput) []ItemVariantInput {
	var out []ItemVariantInput
	seen := make(map[string]bool, len(in))
	for _, v := range in {
		if !seen[v.VariantID] {
			seen[v.VariantID] = true
			out = append(out, v)
		}
	}
	return out
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("item not found")
	case errors.Is(err, ErrCodeTaken):
		return apperror.Conflict("an item with this code already exists")
	case errors.Is(err, ErrCategoryNotFound):
		return fieldError("category_id", "must be a category of this organization")
	case errors.Is(err, ErrParentInvalid):
		return fieldError("parent_id", "must be a top-level item of this organization without variants of its own")
	case errors.Is(err, ErrVariantNotFound):
		return fieldError("variants", "must be variants of this organization")
	case errors.Is(err, ErrHasVariants):
		return apperror.Conflict("item still has variants; delete or move them first")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}

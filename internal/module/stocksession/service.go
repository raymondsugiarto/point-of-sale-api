package stocksession

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Caller is who is acting: the organization they work in, their user id, and whether they may see
// and manage every driver's sessions (stock_session.manage_all) or only their own.
type Caller struct {
	OrganizationID string
	UserID         string
	CanAll         bool
}

// Service holds the stock-session rules.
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

// visible loads a session the caller may see. A session of another driver is reported as not found
// to a driver, so its existence is not revealed.
func (s *Service) visible(ctx context.Context, c Caller, id string) (Row, error) {
	row, err := s.repo.Get(ctx, c.OrganizationID, id)
	if err != nil {
		return Row{}, mapRepoErr(err)
	}
	if !c.CanAll && row.DriverID != c.UserID {
		return Row{}, apperror.NotFound("stock session not found")
	}
	return row, nil
}

func parseDate(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	d, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, fieldError(field, "must be YYYY-MM-DD")
	}
	return &d, nil
}

// List returns one page of sessions, newest first. A driver only sees their own.
func (s *Service) List(ctx context.Context, c Caller, in ListStockSessionsInput) (pagination.ListOutput[StockSessionOutput], error) {
	in.Normalize()
	from, err := parseDate("date_from", in.DateFrom)
	if err != nil {
		return pagination.ListOutput[StockSessionOutput]{}, err
	}
	to, err := parseDate("date_to", in.DateTo)
	if err != nil {
		return pagination.ListOutput[StockSessionOutput]{}, err
	}
	driver := in.DriverID
	if !c.CanAll {
		driver = c.UserID
	}
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: c.OrganizationID, DriverID: driver, Status: in.Status, From: from, To: to,
		Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[StockSessionOutput]{}, mapRepoErr(err)
	}
	items := make([]StockSessionOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOutput(r, false))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one session with its carried items.
func (s *Service) Get(ctx context.Context, c Caller, id string) (StockSessionOutput, error) {
	row, err := s.visible(ctx, c, id)
	if err != nil {
		return StockSessionOutput{}, err
	}
	return toOutput(row, true), nil
}

// carried turns the requested lines into stock_session_item rows with a snapshot of each item's
// price, cost and commission. Duplicate items, unknown or inactive items are rejected.
func (s *Service) carried(ctx context.Context, organizationID, sessionID string, lines []CarriedItemInput, now time.Time) ([]Item, error) {
	ids := make([]string, 0, len(lines))
	seen := make(map[string]bool, len(lines))
	for _, l := range lines {
		if seen[l.ItemID] {
			return nil, fieldError("items", "an item appears twice; combine its quantities")
		}
		seen[l.ItemID] = true
		ids = append(ids, l.ItemID)
	}
	refs := map[string]ItemRef{}
	if len(ids) > 0 {
		found, err := s.repo.ItemRefs(ctx, organizationID, ids)
		if err != nil {
			return nil, mapRepoErr(err)
		}
		for _, r := range found {
			refs[r.ID] = r
		}
	}
	items := make([]Item, 0, len(lines))
	for _, l := range lines {
		ref, ok := refs[l.ItemID]
		if !ok || !ref.IsActive {
			return nil, fieldError("items", "every item must be an active item of this organization")
		}
		if l.OutQty == 0 {
			continue // quantity 0 drops the line
		}
		items = append(items, Item{
			ID: uuid.NewString(), OrganizationID: organizationID, StockSessionID: sessionID,
			ItemID: ref.ID, ItemName: ref.Name, OutQty: l.OutQty, Price: ref.Price,
			CostPrice: ref.CostPrice, Commission: ref.Commission, CreatedAt: &now, UpdatedAt: &now,
		})
	}
	return items, nil
}

// Start opens a session (Start Shift). A driver starts their own; stock_session.manage_all may start
// one for another driver. A driver has at most one open session (409).
func (s *Service) Start(ctx context.Context, c Caller, in CreateStockSessionInput) (StockSessionOutput, error) {
	driverID := c.UserID
	if in.DriverID != "" && in.DriverID != c.UserID {
		if !c.CanAll {
			return StockSessionOutput{}, apperror.Forbidden("only an admin can start a session for another driver")
		}
		driverID = in.DriverID
	}
	isDriver, err := s.repo.IsDriver(ctx, c.OrganizationID, driverID)
	if err != nil {
		return StockSessionOutput{}, mapRepoErr(err)
	}
	if !isDriver {
		return StockSessionOutput{}, fieldError("driver_id", "must be a user with the DRIVER role in this organization")
	}

	date, err := s.sessionDate(ctx, c.OrganizationID, in.SessionDate)
	if err != nil {
		return StockSessionOutput{}, err
	}
	now := s.now()
	sess := StockSession{
		ID: uuid.NewString(), OrganizationID: c.OrganizationID, DriverID: driverID, SessionDate: date,
		Status: StatusOpen, OpenedAt: &now, Notes: strings.TrimSpace(in.Notes), CreatedBy: c.UserID,
		CreatedAt: &now, UpdatedAt: &now,
	}
	items, err := s.carried(ctx, c.OrganizationID, sess.ID, in.Items, now)
	if err != nil {
		return StockSessionOutput{}, err
	}
	if len(items) == 0 {
		return StockSessionOutput{}, fieldError("items", "carry at least one item")
	}
	if err := s.repo.Create(ctx, sess, items); err != nil {
		return StockSessionOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, sess.ID)
}

// sessionDate is the requested date, or today in the organization's time zone.
func (s *Service) sessionDate(ctx context.Context, organizationID, raw string) (time.Time, error) {
	if d, err := parseDate("session_date", raw); err != nil || d != nil {
		if err != nil {
			return time.Time{}, err
		}
		return *d, nil
	}
	tz, err := s.repo.Timezone(ctx, organizationID)
	if err != nil {
		return time.Time{}, mapRepoErr(err)
	}
	loc, lerr := time.LoadLocation(tz)
	if lerr != nil {
		loc = time.UTC
	}
	y, m, d := s.now().In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
}

// Update changes the notes and/or the carried quantities of an open session.
func (s *Service) Update(ctx context.Context, c Caller, id string, in UpdateStockSessionInput) (StockSessionOutput, error) {
	if _, err := s.visible(ctx, c, id); err != nil {
		return StockSessionOutput{}, err
	}
	now := s.now()
	var items []Item
	if in.Items != nil {
		var err error
		if items, err = s.carried(ctx, c.OrganizationID, id, in.Items, now); err != nil {
			return StockSessionOutput{}, err
		}
		if len(items) == 0 {
			return StockSessionOutput{}, fieldError("items", "carry at least one item")
		}
	}
	var notes *string
	if in.Notes != nil {
		n := strings.TrimSpace(*in.Notes)
		notes = &n
	}
	if err := s.repo.Update(ctx, c.OrganizationID, id, notes, items, now); err != nil {
		return StockSessionOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, id)
}

// Close ends a session (Close Shift) and records what came back. Quantities not listed come back as 0;
// none may exceed what was carried.
func (s *Service) Close(ctx context.Context, c Caller, id string, in CloseStockSessionInput) (StockSessionOutput, error) {
	if _, err := s.visible(ctx, c, id); err != nil {
		return StockSessionOutput{}, err
	}
	returns := make(map[string]int, len(in.Items))
	for _, l := range in.Items {
		if _, dup := returns[l.ItemID]; dup {
			return StockSessionOutput{}, fieldError("items", "an item appears twice; combine its quantities")
		}
		returns[l.ItemID] = l.ReturnQty
	}
	var notes *string
	if in.Notes != nil {
		n := strings.TrimSpace(*in.Notes)
		notes = &n
	}
	if err := s.repo.Close(ctx, c.OrganizationID, id, returns, notes, in.ReportedAmount, s.now()); err != nil {
		return StockSessionOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, id)
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("stock session not found")
	case errors.Is(err, ErrNotOpen):
		return apperror.Conflict("the stock session is already closed")
	case errors.Is(err, ErrOpenExists):
		return apperror.Conflict("this driver already has an open stock session; close it first")
	case errors.Is(err, ErrReturnExceeds):
		return fieldError("items", "return_qty cannot exceed the carried quantity")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}

package activitylog

import (
	"context"
	"strings"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Service lists the log of one organization.
type Service struct {
	repo Repository
	zone *time.Location
}

// NewService builds the service. Date filters are read as calendar dates in zone (the default
// organization time zone, Asia/Jakarta, is a fixed UTC+7).
func NewService(repo Repository) *Service {
	return &Service{repo: repo, zone: time.FixedZone("WIB", 7*60*60)}
}

// List returns one page of the organization's log, newest first.
func (s *Service) List(ctx context.Context, organizationID string, in ListActivityLogsInput) (pagination.ListOutput[ActivityLogOutput], error) {
	in.Normalize()
	if in.Action != "" && !IsAction(in.Action) {
		return pagination.ListOutput[ActivityLogOutput]{}, apperror.Validation([]apperror.ErrorDetail{{Field: "action", Message: "is not a known action"}})
	}
	from, to, err := s.dateRange(in.DateFrom, in.DateTo)
	if err != nil {
		return pagination.ListOutput[ActivityLogOutput]{}, err
	}
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, UserID: in.UserID, Action: in.Action, EntityID: in.EntityID,
		Search: strings.TrimSpace(in.Search), From: from, To: to, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[ActivityLogOutput]{}, apperror.Internal(err)
	}
	items := make([]ActivityLogOutput, 0, len(rows))
	for _, r := range rows {
		o := ActivityLogOutput{
			ID: r.ID, UserID: r.UserID, UserName: r.UserName, Action: r.Action, EntityType: r.EntityType,
			EntityID: r.EntityID, EntityLabel: r.EntityLabel, Changes: r.Changes,
		}
		if r.CreatedAt != nil {
			o.CreatedAt = r.CreatedAt.UTC()
		}
		items = append(items, o)
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Users lists everyone who appears in the organization's log, by name (filter options).
func (s *Service) Users(ctx context.Context, organizationID string) (pagination.ListOutput[UserOutput], error) {
	users, err := s.repo.Users(ctx, organizationID)
	if err != nil {
		return pagination.ListOutput[UserOutput]{}, apperror.Internal(err)
	}
	out := make([]UserOutput, 0, len(users))
	for _, u := range users {
		out = append(out, UserOutput{ID: u.ID, Name: u.Name})
	}
	return pagination.NewAll(out), nil
}

// dateRange turns two inclusive YYYY-MM-DD dates into [from, to) instants in the zone.
func (s *Service) dateRange(fromRaw, toRaw string) (*time.Time, *time.Time, error) {
	var from, to *time.Time
	if fromRaw != "" {
		d, err := time.ParseInLocation("2006-01-02", fromRaw, s.zone)
		if err != nil {
			return nil, nil, apperror.Validation([]apperror.ErrorDetail{{Field: "date_from", Message: "must be YYYY-MM-DD"}})
		}
		from = &d
	}
	if toRaw != "" {
		d, err := time.ParseInLocation("2006-01-02", toRaw, s.zone)
		if err != nil {
			return nil, nil, apperror.Validation([]apperror.ErrorDetail{{Field: "date_to", Message: "must be YYYY-MM-DD"}})
		}
		end := d.AddDate(0, 0, 1)
		to = &end
	}
	if from != nil && to != nil && !to.After(*from) {
		return nil, nil, apperror.Validation([]apperror.ErrorDetail{{Field: "date_to", Message: "must not be before date_from"}})
	}
	return from, to, nil
}

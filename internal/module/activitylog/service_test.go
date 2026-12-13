package activitylog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

type fakeRepo struct {
	Repository
	got ListParams
}

func (r *fakeRepo) List(_ context.Context, p ListParams) ([]Row, int64, error) {
	r.got = p
	return nil, 0, nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_List(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	repo := &fakeRepo{}
	svc := NewService(repo)
	out, err := svc.List(ctx, "org-1", ListActivityLogsInput{DateFrom: "2026-11-01", DateTo: "2026-11-02", Search: " Kopi "})
	if err != nil {
		t.Fatal(err)
	}
	if out.Items == nil || out.Pagination.Page != 1 || out.Pagination.PageSize != pagination.DefaultPageSize {
		t.Fatalf("list shape = %+v", out)
	}
	wib := time.FixedZone("WIB", 7*60*60)
	if repo.got.OrganizationID != "org-1" || repo.got.Search != "Kopi" ||
		!repo.got.From.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, wib)) ||
		!repo.got.To.Equal(time.Date(2026, 11, 3, 0, 0, 0, 0, wib)) { // dateTo is inclusive → next midnight
		t.Fatalf("repository params = %+v", repo.got)
	}

	tests := []struct {
		name string
		in   ListActivityLogsInput
	}{
		{"unknown action", ListActivityLogsInput{Action: "invoice.create"}},
		{"reversed range", ListActivityLogsInput{DateFrom: "2026-11-05", DateTo: "2026-11-01"}},
		{"malformed date", ListActivityLogsInput{DateFrom: "01-11-2026"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.List(ctx, "org-1", tt.in); codeOf(err) != apperror.CodeValidation {
				t.Fatalf("code = %q (err %v), want VALIDATION_ERROR", codeOf(err), err)
			}
		})
	}
}

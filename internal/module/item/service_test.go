package item

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/activitylog"
)

// fakeRepo is an in-memory store with the same rules as the GORM repository.
type fakeRepo struct {
	Repository
	items      map[string]Item
	categories map[string]bool
	variants   map[string]string // known variant id → name
	links      map[string][]ItemVariantInput
	logs       []activitylog.Entry
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{items: map[string]Item{}, categories: map[string]bool{"cat-1": true},
		variants: map[string]string{"v-straw": "Strawberry", "v-caramel": "Caramel"}, links: map[string][]ItemVariantInput{}}
}

func (r *fakeRepo) check(it Item) error {
	for _, o := range r.items {
		if o.ID != it.ID && it.Code != "" && strings.EqualFold(o.Code, it.Code) {
			return ErrCodeTaken
		}
	}
	if it.CategoryID != "" && !r.categories[it.CategoryID] {
		return ErrCategoryNotFound
	}
	if it.ParentID != "" {
		p, ok := r.items[it.ParentID]
		if !ok || p.ParentID != "" || p.ID == it.ID {
			return ErrParentInvalid
		}
	}
	return nil
}

func (r *fakeRepo) sync(it Item, vs []ItemVariantInput) error {
	for _, v := range vs {
		if _, ok := r.variants[v.VariantID]; !ok {
			return ErrVariantNotFound
		}
	}
	r.links[it.ID] = vs
	return nil
}

func (r *fakeRepo) Create(_ context.Context, it Item, variants []ItemVariantInput, e activitylog.Entry) error {
	if err := r.check(it); err != nil {
		return err
	}
	if err := r.sync(it, variants); err != nil {
		return err
	}
	r.items[it.ID] = it
	r.logs = append(r.logs, e)
	return nil
}

func (r *fakeRepo) Update(_ context.Context, it Item, variants []ItemVariantInput, e activitylog.Entry) error {
	if _, ok := r.items[it.ID]; !ok {
		return ErrNotFound
	}
	if err := r.check(it); err != nil {
		return err
	}
	if variants != nil {
		if err := r.sync(it, variants); err != nil {
			return err
		}
	}
	r.items[it.ID] = it
	r.logs = append(r.logs, e)
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	it, ok := r.items[id]
	if !ok {
		return Row{}, ErrNotFound
	}
	row := Row{Item: it}
	for _, v := range r.links[id] {
		row.Variants = append(row.Variants, VariantRef{ID: v.VariantID, Name: r.variants[v.VariantID], IsActive: true, ExtraPrice: v.ExtraPrice})
	}
	return row, nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_Create(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)

	latte, err := svc.Create(ctx, "org-1", "user-1", CreateItemInput{Name: "  Es   Latte ", Code: " LAT ", Price: 22000, CostPrice: 9000, Commission: 1500})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if latte.Name != "Es Latte" || latte.Code != "LAT" || !latte.IsActive || latte.Price != 22000 {
		t.Fatalf("unexpected item: %+v", latte)
	}
	if len(repo.logs) != 1 || repo.logs[0].Action != activitylog.ActionItemCreate || repo.logs[0].EntityLabel != "Es Latte" {
		t.Fatalf("audit entry = %+v", repo.logs)
	}

	tests := []struct {
		name string
		in   CreateItemInput
		want apperror.Code
	}{
		{"empty name", CreateItemInput{Name: " "}, apperror.CodeValidation},
		{"code taken, case-insensitive", CreateItemInput{Name: "Lain", Code: "lat"}, apperror.CodeConflict},
		{"unknown category", CreateItemInput{Name: "A", CategoryID: "cat-x"}, apperror.CodeValidation},
		{"known category", CreateItemInput{Name: "B", CategoryID: "cat-1"}, ""},
		{"variant of a top-level item", CreateItemInput{Name: "Large", ParentID: latte.ID}, ""},
		{"parent that does not exist", CreateItemInput{Name: "C", ParentID: "nope"}, apperror.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Create(ctx, "org-1", "user-1", tt.in); codeOf(err) != tt.want {
				t.Fatalf("code = %q (err %v), want %q", codeOf(err), err, tt.want)
			}
		})
	}
}

func TestService_UpdateLogsOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)
	it, _ := svc.Create(ctx, "org-1", "user-1", CreateItemInput{Name: "Americano", Price: 18000})

	price, off := int64(20000), false
	out, err := svc.Update(ctx, "org-1", "user-2", it.ID, UpdateItemInput{Price: &price, IsActive: &off})
	if err != nil || out.Price != 20000 || out.IsActive {
		t.Fatalf("update: %+v, %v", out, err)
	}
	last := repo.logs[len(repo.logs)-1]
	if last.Action != activitylog.ActionItemUpdate || last.UserID != "user-2" || len(last.Changes) != 2 {
		t.Fatalf("audit entry = %+v", last)
	}
	if last.Changes[0].Field != "price" || last.Changes[0].Before != "18000" || last.Changes[0].After != "20000" {
		t.Fatalf("price change = %+v", last.Changes[0])
	}

	if _, err := svc.Update(ctx, "org-1", "user-2", "missing", UpdateItemInput{Price: &price}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("missing item: %v", err)
	}
}

func TestService_Variants(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)

	matcha, err := svc.Create(ctx, "org-1", "user-1", CreateItemInput{
		Name: "Matcha", Price: 25000, Variants: []ItemVariantInput{{VariantID: "v-straw", ExtraPrice: 3000}, {VariantID: "v-caramel"}, {VariantID: "v-straw", ExtraPrice: 9}},
	})
	if err != nil || len(matcha.Variants) != 2 {
		t.Fatalf("create with variants: %+v, %v", matcha, err)
	}
	if matcha.Variants[0].ExtraPrice != 3000 || matcha.Variants[1].ExtraPrice != 0 {
		t.Fatalf("extra prices (first duplicate wins): %+v", matcha.Variants)
	}

	if _, err := svc.Create(ctx, "org-1", "user-1", CreateItemInput{Name: "Kopi", Variants: []ItemVariantInput{{VariantID: "v-none"}}}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("unknown variant: %v", err)
	}

	// Not sent: the variants stay. Sent empty: they are removed. Sent with ids: they are replaced.
	price := int64(26000)
	out, err := svc.Update(ctx, "org-1", "user-1", matcha.ID, UpdateItemInput{Price: &price})
	if err != nil || len(out.Variants) != 2 {
		t.Fatalf("update without variants: %+v, %v", out, err)
	}
	one := []ItemVariantInput{{VariantID: "v-caramel", ExtraPrice: 2500}}
	if out, err = svc.Update(ctx, "org-1", "user-1", matcha.ID, UpdateItemInput{Variants: &one}); err != nil || len(out.Variants) != 1 || out.Variants[0].Name != "Caramel" || out.Variants[0].ExtraPrice != 2500 {
		t.Fatalf("replace variants: %+v, %v", out, err)
	}
	none := []ItemVariantInput{}
	if out, err = svc.Update(ctx, "org-1", "user-1", matcha.ID, UpdateItemInput{Variants: &none}); err != nil || len(out.Variants) != 0 {
		t.Fatalf("clear variants: %+v, %v", out, err)
	}
	bad := []ItemVariantInput{{VariantID: "v-none"}}
	if _, err = svc.Update(ctx, "org-1", "user-1", matcha.ID, UpdateItemInput{Variants: &bad}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("unknown variant on update: %v", err)
	}
}

func TestService_PointsEarned(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)
	it, err := svc.Create(ctx, "org-1", "user-1", CreateItemInput{Name: "Latte", Price: 22000, PointsEarned: 5})
	if err != nil || it.PointsEarned != 5 {
		t.Fatalf("create: %+v, %v", it, err)
	}
	more := 8
	out, err := svc.Update(ctx, "org-1", "user-1", it.ID, UpdateItemInput{PointsEarned: &more})
	if err != nil || out.PointsEarned != 8 {
		t.Fatalf("update: %+v, %v", out, err)
	}
	last := repo.logs[len(repo.logs)-1]
	if len(last.Changes) != 1 || last.Changes[0].Field != "points_earned" || last.Changes[0].After != "8" {
		t.Fatalf("audit = %+v", last.Changes)
	}
	// Not sent: unchanged.
	price := int64(23000)
	if out, _ = svc.Update(ctx, "org-1", "user-1", it.ID, UpdateItemInput{Price: &price}); out.PointsEarned != 8 {
		t.Fatalf("points changed without being sent: %+v", out)
	}
}

func (r *fakeRepo) Reorder(_ context.Context, _ string, ids []string, _ time.Time) ([]string, error) {
	for _, id := range ids {
		if _, ok := r.items[id]; !ok {
			return nil, ErrNotFound
		}
	}
	return append([]string{}, ids...), nil
}

func TestService_Reorder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)
	a, _ := svc.Create(ctx, "org-1", "u", CreateItemInput{Name: "A"})
	b, _ := svc.Create(ctx, "org-1", "u", CreateItemInput{Name: "B"})

	out, err := svc.Reorder(ctx, "org-1", ReorderItemsInput{ItemIDs: []string{b.ID, a.ID}})
	if err != nil || len(out.ItemIDs) != 2 || out.ItemIDs[0] != b.ID {
		t.Fatalf("reorder: %+v, %v", out, err)
	}
	if _, err := svc.Reorder(ctx, "org-1", ReorderItemsInput{ItemIDs: []string{a.ID, a.ID}}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("repeated id: %v", err)
	}
	if _, err := svc.Reorder(ctx, "org-1", ReorderItemsInput{ItemIDs: []string{"nope"}}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("unknown id: %v", err)
	}
}

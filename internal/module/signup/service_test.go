package signup

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

type fakeRepo struct {
	err error
	got New
}

func (f *fakeRepo) Create(_ context.Context, n New, _ time.Time) error { f.got = n; return f.err }

func newSvc(r *fakeRepo) *Service {
	return NewService(r, password.New(password.Params{Iterations: 1, MemoryKiB: 8, Parallelism: 1, SaltBytes: 16, HashBytes: 32}))
}

func valid() Input {
	return Input{BusinessName: "  Kopi   Senja ", FullName: "Budi Santoso", Phone: "0812-3456-7890", Username: "Budi.S", Password: "secret123"}
}

func status(err error) int {
	var ae *apperror.Error
	if errors.As(err, &ae) {
		return ae.Status
	}
	return 0
}

func TestSignUpOK(t *testing.T) {
	r := &fakeRepo{}
	out, err := newSvc(r).SignUp(context.Background(), valid())
	if err != nil {
		t.Fatal(err)
	}
	if out.Organization.Name != "Kopi Senja" || out.Organization.Status != "active" || out.Organization.ID == "" {
		t.Fatalf("organization = %+v", out.Organization)
	}
	if out.User.Username != "budi.s" || out.User.Phone != "+6281234567890" || out.User.Roles[0] != "ADMIN" {
		t.Fatalf("user = %+v", out.User)
	}
	if r.got.PhoneLogin != "081234567890" || r.got.PasswordHash == "" || r.got.PasswordHash == "secret123" {
		t.Fatalf("stored = %+v", r.got)
	}
}

func TestSignUpValidation(t *testing.T) {
	for name, mut := range map[string]func(*Input){
		"business":     func(i *Input) { i.BusinessName = "  " },
		"full name":    func(i *Input) { i.FullName = "" },
		"phone":        func(i *Input) { i.Phone = "123" },
		"username":     func(i *Input) { i.Username = "1abc" },
		"username len": func(i *Input) { i.Username = "ab" },
		"password":     func(i *Input) { i.Password = "short" },
	} {
		in := valid()
		mut(&in)
		if _, err := newSvc(&fakeRepo{}).SignUp(context.Background(), in); status(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestSignUpConflicts(t *testing.T) {
	for _, e := range []error{ErrUsernameTaken, ErrPhoneTaken} {
		if _, err := newSvc(&fakeRepo{err: e}).SignUp(context.Background(), valid()); status(err) != http.StatusConflict {
			t.Errorf("%v: err = %v", e, err)
		}
	}
	if _, err := newSvc(&fakeRepo{err: errors.New("db down")}).SignUp(context.Background(), valid()); status(err) != http.StatusInternalServerError {
		t.Errorf("err = %v", err)
	}
}

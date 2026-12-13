package access

import "testing"

// Every catalogue code must look like module.action, appear once per
// scope, and the DRIVER subset must be part of the organization catalogue.
func TestCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Catalogue() {
		if !ValidCode(p.Code) {
			t.Errorf("%s: not module.action", p.Code)
		}
		if !ValidScope(p.Scope) {
			t.Errorf("%s: invalid scope %q", p.Code, p.Scope)
		}
		key := p.Scope + ":" + p.Code
		if seen[key] {
			t.Errorf("%s duplicated", key)
		}
		seen[key] = true
	}
	for _, c := range DriverPermissionCodes {
		if !seen[ScopeOrganization+":"+c] {
			t.Errorf("driver permission %s is not in the organization catalogue", c)
		}
	}
	// Money, points and master data stay with the Admin Organisasi.
	driver := map[string]bool{}
	for _, c := range DriverPermissionCodes {
		driver[c] = true
	}
	for _, c := range []string{"point_config.manage", "point_mutation.adjust", "reward.manage",
		"redemption.void", "user.manage", "driver_qr.manage", "item.manage", "stock_session.manage_all", "order.manage_all"} {
		if driver[c] {
			t.Errorf("driver must not hold %s", c)
		}
	}
}

func TestIsSystemRole(t *testing.T) {
	org := "o1"
	for _, tc := range []struct {
		r    Role
		want bool
	}{
		{Role{Name: RoleRoot}, true},
		{Role{Name: "SUPPORT"}, false},
		{Role{OrganizationID: &org, Name: RoleAdmin}, true},
		{Role{OrganizationID: &org, Name: RoleDriver}, true},
		{Role{OrganizationID: &org, Name: "CASHIER"}, false},
	} {
		if got := tc.r.IsSystem(); got != tc.want {
			t.Errorf("%+v: IsSystem = %v, want %v", tc.r, got, tc.want)
		}
	}
}

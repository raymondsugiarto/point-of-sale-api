package access

// PermissionSeed is one entry of the master permission catalogue.
type PermissionSeed struct {
	Code  string
	Scope string
}

// OrganizationPermissionCodes is the catalogue of the Admin Console
// (scope organization). ADMIN holds all of it; DRIVER the subset in
// DriverPermissionCodes. A code guards a route (Require) and, for the
// "own" rows, the service additionally limits a driver to their own data. Codes ending in
// ".manage_all" lift that limit and are held by ADMIN only.
var OrganizationPermissionCodes = []string{
	"dashboard.read",
	"item.read", "item.manage",
	"user.read", "user.manage",
	"driver_qr.manage",
	"stock_session.read", "stock_session.manage", "stock_session.manage_all",
	"order.read", "order.create", "order.pickup", "order.manage_all",
	"driver_location.read", "driver_location.manage",
	"customer.read",
	"customer_otp.verify",
	"point_config.read", "point_config.manage",
	"point_mutation.read", "point_mutation.adjust",
	"reward.read", "reward.manage",
	"redemption.read", "redemption.create", "redemption.void",
	"payroll.read", "payroll.manage",
	"cash.read", "cash.manage",
	"accounting.read", "accounting.manage",
	"report.read",
	"activity_log.read",
}

// DriverPermissionCodes is what the built-in DRIVER role holds.
var DriverPermissionCodes = []string{
	"dashboard.read",
	"item.read",
	"stock_session.read", "stock_session.manage",
	"order.read", "order.create", "order.pickup",
	"driver_location.read", "driver_location.manage",
	"customer_otp.verify",
	"reward.read",
	"redemption.create",
}

// PlatformPermissionCodes is the catalogue of the Platform Console (scope
// platform). Only ROOT and roles under it hold them.
var PlatformPermissionCodes = []string{
	"dashboard.read",
	"organization.read", "organization.create", "organization.update",
	"organization_user.read", "organization_user.create",
	"organization_user.update", "organization_user.delete",
	"role.manage", "permission.manage", "user_role.manage",
}

// Catalogue lists every seeded permission, platform first.
func Catalogue() []PermissionSeed {
	out := make([]PermissionSeed, 0, len(PlatformPermissionCodes)+len(OrganizationPermissionCodes))
	for _, c := range PlatformPermissionCodes {
		out = append(out, PermissionSeed{Code: c, Scope: ScopePlatform})
	}
	for _, c := range OrganizationPermissionCodes {
		out = append(out, PermissionSeed{Code: c, Scope: ScopeOrganization})
	}
	return out
}

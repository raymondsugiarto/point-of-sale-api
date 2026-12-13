// Package organization is the merchants (tenants) on BrewFlow: the Platform Console's organization
// endpoints, the organization's own domain, and the domain → organization lookup used by sign-in.
//
//	organization.go  entity, statuses, domain normalization
//	dto.go           payloads and response data
//	repository.go    storage interface + GORM implementation
//	service.go       rules (domain unique, time zone valid, roles provisioned on create)
//	resolver.go      host → organization lookup with a short cache
//	handler.go       HTTP
//	router.go        routes
package organization

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Statuses (organization.status).
const (
	StatusActive   = "active"
	StatusInactive = "inactive"
)

// DefaultTimezone is used when an organization is created without one.
const DefaultTimezone = "Asia/Jakarta"

// Organization mirrors the `organization` table.
type Organization struct {
	ID        string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	Code      string         `gorm:"column:code;type:varchar(100)"`
	Name      string         `gorm:"column:name;type:varchar(255)"`
	Origin    string         `gorm:"column:origin;type:varchar(255)"`
	Timezone  string         `gorm:"column:timezone;type:varchar(64)"`
	Status    string         `gorm:"column:status;type:varchar(32)"`
	CreatedAt *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `organization`.
func (Organization) TableName() string { return "organization" }

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*(:[0-9]{1,5})?$`)

// NormalizeOrigin turns user input or an Origin header ("https://Kopi.Contoh.ID/",
// "kopi.contoh.id:443") into the stored form: a lowercase host with a port only when it is not the
// scheme default. ok is false when raw is not a host.
func NormalizeOrigin(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "null" {
		return "", false
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil {
		return "", false
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	if len(host) > 255 || !hostPattern.MatchString(host) {
		return "", false
	}
	return host, true
}

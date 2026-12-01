package changes

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// MaxTenantName is the longest name a tenant is given.
const MaxTenantName = 80

// TenantChange is a save of one tenant's name.
type TenantChange struct {
	// Key is the tenant's key as healthmodels.TenantKey makes it
	Key string
	// Name is the name to give; empty removes it
	Name string
}

// CheckKey is the refusal (reply.Invalid) of a key that is not one line of text.
func (c TenantChange) CheckKey() error {
	if c.Key == "" || len([]rune(c.Key)) > healthmodels.MaxTenantKey || strings.ContainsFunc(c.Key, unicode.IsControl) {
		return reply.Invalid("A tenant key is one line of text.")
	}
	return nil
}

// Check is the refusal (reply.Invalid) of a key or a name that is not one line of text.
func (c TenantChange) Check() error {
	if err := c.CheckKey(); err != nil {
		return err
	}
	if name := strings.TrimSpace(c.Name); len([]rune(name)) > MaxTenantName || strings.ContainsFunc(name, unicode.IsControl) {
		return reply.Invalid("A tenant's name is one line of at most " + strconv.Itoa(MaxTenantName) + " characters.")
	}
	return nil
}

// ApplyTenant is the rules of a save of a tenant's name. rev is the tenant document's revision now, read the one the
// page read (nil: no check); a save from an older revision is refused with operations.StaleError unless it already sets
// the stored name. The document comes back with its name and lastChange; an empty name means the tenant is removed.
// The same name again changes nothing: the document as it was and an empty text.
func ApplyTenant(rev int64, read *int64, before operations.Tenant, c TenantChange, who audit.Auditor) (operations.Tenant, string, error) {
	if err := c.Check(); err != nil {
		return before, "", err
	}
	name := strings.TrimSpace(c.Name)
	if operations.Stale(rev, read, func() bool { return before.Name == name }) {
		return before, "", operations.StaleError{Last: before.LastChange}
	}
	if before.Name == name {
		return before, "", nil
	}
	what := "named " + name
	if name == "" {
		what = "name removed"
	}
	return operations.Tenant{Name: name, LastChange: &ownership.Change{By: who.By, At: who.Now.UTC(), What: what}}, what, nil
}

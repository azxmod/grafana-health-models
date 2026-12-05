package changes

import (
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The owner actions (docs/contributing/design/model-ownership.md). Who may do which, and whether the team and the model exist, is
// the caller's to check; the rules of the owner are here.
const (
	// OwnerTake makes an unowned model a team's (ownership.ErrOwned when it has an owner)
	OwnerTake = "take"
	// OwnerRelease makes the model unowned: the subscriptions and the notifications switch stay
	OwnerRelease = "release"
	// OwnerSet makes the team the owner, whoever owns it now; no team resets it
	OwnerSet = "set"
)

// OwnerChange is one owner action on a model.
type OwnerChange struct {
	Action string
	// Team is the team's ID (OwnerTake, OwnerSet) and TeamName its name for the change text
	Team, TeamName string
	// FromFile: the settings file's change; any other is refused while the file manages the owner
	FromFile bool
	// FromAPI: the settings API's change; refused while the file manages the owner, not while the API locked it
	FromAPI bool
}

// ApplyOwner is the rules of an owner action on the model as it is now. It returns the model with its ownerChange
// stamped and what changed in words; the same team again, or the same owner, is no change ("" and the model as it was).
func ApplyOwner(before operations.Model, c OwnerChange, who audit.Auditor) (operations.Model, string, error) {
	m := before
	if !c.FromFile && operations.IsManaged(before.Managed, operations.FieldOwner) {
		return before, "", reply.Managed("The settings file sets the model's owner: change it in the file, not here.")
	}
	if !c.FromFile && !c.FromAPI && before.API.Locks(operations.FieldOwner) {
		return before, "", reply.Managed("The settings API locked the model's owner: change it through the API, not here.")
	}
	switch c.Action {
	case OwnerTake:
		if m.Owner == c.Team {
			return before, "", nil // the same team again: nothing changed
		}
		var err error
		if m.Model, err = m.Take(c.Team); err != nil {
			return before, "", err
		}
		what := "taken for " + c.TeamName
		m.Model = m.OwnerChanged(who.By, what, who.Now)
		return m, what, nil
	case OwnerRelease:
		what := "owner removed"
		m.Model = m.Release().OwnerChanged(who.By, what, who.Now)
		return m, what, nil
	case OwnerSet:
		if m.Owner == c.Team {
			return before, "", nil // the same owner again (or none again): nothing changed
		}
		what := "owner reset"
		if c.Team != "" {
			what = "owner set to " + c.TeamName
		}
		m.Model = m.Set(c.Team).OwnerChanged(who.By, what, who.Now)
		return m, what, nil
	}
	return before, "", reply.Invalid(`The action is take, release or set.`)
}

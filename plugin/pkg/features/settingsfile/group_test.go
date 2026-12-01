package settingsfile

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const entraGroup = "11111111-2222-3333-4444-555555555555"

// A team's group is a setting the file manages: it is what the members' sync follows (Team.SyncsGroup), and removing the
// line stops the sync while the value stays.
func TestATeamsGroupIsManagedAndRemovingItEndsTheSync(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: Platform team\n    group: " + strings.ToUpper(entraGroup) + "\n")
	x.apply()
	team := x.ops().Teams["2"]
	if team.Group != strings.ToUpper(entraGroup) || !operations.IsManaged(team.Managed, operations.FieldGroup) || !team.SyncsGroup() {
		t.Fatalf("team %+v", team)
	}
	if shown := team.Shown(nil, "2", nil); shown.Group != entraGroup {
		t.Errorf("shown group %q", shown.Group)
	}
	x.write("teams:\n  - name: Platform team\n    emailMembers: false\n")
	x.apply()
	team = x.ops().Teams["2"]
	if team.SyncsGroup() || team.Shown(nil, "2", nil).Group != "" {
		t.Errorf("a removed group still syncs: %+v", team)
	}
}

func TestAGroupThatIsNoObjectIDIsAFileError(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: Platform team\n    group: Engineers\n")
	x.apply()
	if !strings.Contains(x.notes(), "not an object ID") || x.ops().Teams["2"].Group != "" {
		t.Errorf("notes %q, team %+v", x.notes(), x.ops().Teams["2"])
	}
}

// The group is kept as given, and the same ID in another case is no change (no drift for a provider that sends upper case).
func TestAGroupInAnotherCaseIsNoChange(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: Platform team\n    group: " + strings.ToUpper(entraGroup) + "\n")
	x.apply()
	by := x.ops().Teams["2"].LastChange
	x.write("teams:\n  - name: Platform team\n    group: " + entraGroup + "\n")
	x.apply()
	team := x.ops().Teams["2"]
	if team.Group != strings.ToUpper(entraGroup) || team.LastChange != by {
		t.Errorf("team %+v", team)
	}
}

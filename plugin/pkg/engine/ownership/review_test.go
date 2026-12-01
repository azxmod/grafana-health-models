package ownership

import "testing"

func TestSetToTheCurrentOwnerChangesNothing(t *testing.T) {
	m := Model{Owner: "1", Notifications: on()}
	if got := m.Set("1"); !got.Posting() {
		t.Errorf("set to the owner: %+v", got)
	}
}

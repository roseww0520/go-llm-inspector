package calllog

import "testing"

func TestScope(t *testing.T) {
	for _, tc := range []struct {
		scope Scope
		id    uint64
		deny  bool
	}{
		{Scope{}, 0, true}, {Scope{2, "user", true}, 0, true}, {Scope{2, "user", false}, 2, false},
		{Scope{1, "admin", false}, 1, false}, {Scope{1, "admin", true}, 0, false},
	} {
		id, err := tc.scope.owner()
		if id != tc.id || (err != nil) != tc.deny {
			t.Fatal("scope")
		}
	}
}

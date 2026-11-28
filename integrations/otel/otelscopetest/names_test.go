// File names_test.go tests Names: the union of the three groups, without repeats, sorted.

package otelscopetest

import (
	"reflect"
	"testing"
)

// TestNames checks that Names returns each name once, in order, across the three groups.
func TestNames(t *testing.T) {
	got := Names([]string{"b", "a"}, []string{"a", "c"}, nil)
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names = %v, want %v", got, want)
	}
	if got := Names(nil, nil, nil); len(got) != 0 {
		t.Errorf("Names of nothing = %v, want empty", got)
	}
}

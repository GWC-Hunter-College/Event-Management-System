package events

import (
	"slices"
	"testing"
)

// MySQL promises no order inside the array it returns. Without one, saving an event could
// look like a change of its co-hosts.
func TestClubIDsAreSorted(t *testing.T) {
	var clubs clubIDs
	if err := clubs.Scan([]byte("[6, 4, 12]")); err != nil || !slices.Equal(clubs, clubIDs{4, 6, 12}) {
		t.Errorf("got %v, %v", clubs, err)
	}
	for _, column := range []any{nil, int64(4), []byte(`["4"]`)} {
		if err := new(clubIDs).Scan(column); err == nil {
			t.Errorf("%v was read as club ids", column)
		}
	}
}

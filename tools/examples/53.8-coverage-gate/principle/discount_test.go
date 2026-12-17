package cover

import "testing"

func TestMemberAndDefault(t *testing.T) {
	if got, err := Discount(2000, true); err != nil || got != 1800 {
		t.Fatalf("member: got %d, %v", got, err)
	}
	if got, err := Discount(2000, false); err != nil || got != 2000 {
		t.Fatalf("default: got %d, %v", got, err)
	}
}

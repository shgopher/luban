package cover

import "testing"

func TestErrorAndBulkBranch(t *testing.T) {
	if _, err := Discount(-1, false); err == nil {
		t.Fatal("want invalid total error")
	}
	if got, err := Discount(20000, false); err != nil || got != 19000 {
		t.Fatalf("bulk: got %d, %v", got, err)
	}
}

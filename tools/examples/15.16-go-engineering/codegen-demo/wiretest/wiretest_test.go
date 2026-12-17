package wiretest

import "testing"

func TestInitService(t *testing.T) {
	if got := InitService().Greet("gopher"); got != "hello gopher" {
		t.Fatalf("got %q", got)
	}
}

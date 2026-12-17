package benchdemo

import (
	"os"
	"strings"
	"testing"
)

var sink string

func BenchmarkJoin(b *testing.B) {
	ids := make([]string, 200)
	for i := range ids {
		ids[i] = "order-00001234"
	}
	useFast := os.Getenv("BENCH_IMPL") == "new"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var s string
		if useFast {
			s = JoinFast(ids)
		} else {
			s = JoinSlow(ids)
		}
		sink = s
	}
}

func TestJoinEqual(t *testing.T) {
	ids := []string{"o1", "o2", "o3"}
	if a, b := JoinSlow(ids), JoinFast(ids); a != b {
		t.Fatalf("JoinSlow=%q JoinFast=%q", a, b)
	}
	if strings.Count(JoinFast(ids), ",") != len(ids)-1 {
		t.Fatalf("comma count wrong: %q", JoinFast(ids))
	}
}

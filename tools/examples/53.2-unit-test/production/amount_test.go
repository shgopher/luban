package unitdemo

import "testing"

func TestParseAmount(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    int64
		wantErr bool
	}{
		{"两位小数", "19.90", 1990, false},
		{"一位小数", "19.9", 1990, false},
		{"整数", "19", 1900, false},
		{"零", "0", 0, false},
		{"负数", "-1", 0, true},
		{"科学计数法", "1e3", 0, true},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseAmount(c.in)
			if (err != nil) != c.wantErr || got != c.want {
				t.Fatalf("ParseAmount(%q) = %d, %v; want %d, wantErr=%v", c.in, got, err, c.want, c.wantErr)
			}
		})
	}
}

func FuzzParseAmount(f *testing.F) {
	f.Add("19.90")
	f.Add("0")
	f.Add("-1")
	f.Add("1e3")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseAmount(s)
	})
}

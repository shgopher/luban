package main

import "testing"

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		c    Config
		ok   bool
	}{
		{"正常", Config{TimeoutMS: 800, Retry: 2}, true},
		{"超时为 0", Config{TimeoutMS: 0, Retry: 2}, false},
		{"超时超上限", Config{TimeoutMS: 60001, Retry: 2}, false},
		{"重试为负", Config{TimeoutMS: 800, Retry: -1}, false},
		{"重试超上限", Config{TimeoutMS: 800, Retry: 6}, false},
	}
	for _, tc := range cases {
		err := validate(tc.c)
		if (err == nil) != tc.ok {
			t.Fatalf("%s：validate(%+v) = %v，期望 ok=%v", tc.name, tc.c, err, tc.ok)
		}
	}
}

package iptables

import (
	"reflect"
	"testing"
)

func TestWithWaitFlag(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"mutating command gets -w", []string{"-t", "filter", "-L", "INPUT"}, []string{"-w", "-t", "filter", "-L", "INPUT"}},
		{"version long option skipped", []string{"--version"}, []string{"--version"}},
		{"version short option skipped", []string{"-V"}, []string{"-V"}},
		{"existing -w preserved", []string{"-w", "-L"}, []string{"-w", "-L"}},
		{"existing --wait preserved", []string{"--wait", "5", "-L"}, []string{"--wait", "5", "-L"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := withWaitFlag(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("withWaitFlag(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

package utils

import (
	"reflect"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "simple", input: "-t nat -A INPUT -p tcp", want: []string{"-t", "nat", "-A", "INPUT", "-p", "tcp"}},
		{name: "quoted comment", input: `-m comment --comment "hello world" -j ACCEPT`, want: []string{"-m", "comment", "--comment", "hello world", "-j", "ACCEPT"}},
		{name: "single quotes", input: `--comment 'a b'`, want: []string{"--comment", "a b"}},
		{name: "escaped space", input: `--comment a\ b`, want: []string{"--comment", "a b"}},
		{name: "whitespace", input: "  -A\tINPUT \n -j DROP  ", want: []string{"-A", "INPUT", "-j", "DROP"}},
		{name: "empty", input: "   ", want: []string{}},
		{name: "unterminated quote", input: `--comment "abc`, wantErr: true},
		{name: "dangling escape", input: `abc\`, wantErr: true},
		{name: "nul byte", input: "abc\x00def", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SplitArgs(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

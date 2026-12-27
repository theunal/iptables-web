package iptables

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeTable(t *testing.T) {
	for _, table := range []string{"", "raw", "mangle", "nat", "filter"} {
		got, err := normalizeTable(table)
		if err != nil {
			t.Fatalf("normalizeTable(%q) unexpected error: %v", table, err)
		}
		want := table
		if want == "" {
			want = "filter"
		}
		if got != want {
			t.Fatalf("normalizeTable(%q) = %q, want %q", table, got, want)
		}
	}
	for _, table := range []string{"security", "filter;rm", "FILTER", "nat\n"} {
		if _, err := normalizeTable(table); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("normalizeTable(%q) error = %v, want ErrInvalidArgument", table, err)
		}
	}
}

func TestValidateChain(t *testing.T) {
	for _, chain := range []string{"INPUT", "DOCKER-USER", "custom_chain_1", "A"} {
		if err := validateChain(chain, true); err != nil {
			t.Fatalf("validateChain(%q) unexpected error: %v", chain, err)
		}
	}
	valid := []string{"INPUT", "DOCKER-USER", "_chain", strings.Repeat("a", 64)}
	for _, chain := range valid {
		if err := validateChain(chain, true); err != nil {
			t.Fatalf("validateChain(%q) unexpected error: %v", chain, err)
		}
	}
	invalid := []string{"INPUT;rm", "a b", "chain$(id)", "ç", strings.Repeat("a", 65), "-A", "-I", "chain.name", ""}
	for _, chain := range invalid {
		if err := validateChain(chain, true); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("validateChain(%q) error = %v, want ErrInvalidArgument", chain, err)
		}
	}
	if err := validateChain("", true); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("validateChain(\"\") error = %v, want ErrInvalidArgument", err)
	}
	if err := validateChain("", false); err != nil {
		t.Fatalf("validateChain(\"\", false) unexpected error: %v", err)
	}
}

func TestParseRuleID(t *testing.T) {
	for input, want := range map[string]int{"1": 1, "42": 42, "1000000": 1000000} {
		got, err := parseRuleID(input)
		if err != nil || got != want {
			t.Fatalf("parseRuleID(%q) = %d, %v; want %d, nil", input, got, err, want)
		}
	}
	for _, input := range []string{"", "0", "-1", "1000001", "abc", "1.5", " 1"} {
		if _, err := parseRuleID(input); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("parseRuleID(%q) error = %v, want ErrInvalidArgument", input, err)
		}
	}
}

func TestParseRuleArgs(t *testing.T) {
	tokens, err := parseRuleArgs(`-p tcp --dport 80 -m comment --comment "hello world" -j ACCEPT`)
	if err != nil {
		t.Fatalf("parseRuleArgs unexpected error: %v", err)
	}
	want := []string{"-p", "tcp", "--dport", "80", "-m", "comment", "--comment", "hello world", "-j", "ACCEPT"}
	if !reflect.DeepEqual(tokens, want) {
		t.Fatalf("parseRuleArgs = %#v, want %#v", tokens, want)
	}
	if _, err := parseRuleArgs("   "); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("empty args error = %v, want ErrInvalidArgument", err)
	}
	if _, err := parseRuleArgs(`--comment "unterminated`); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("unterminated quote error = %v, want ErrInvalidArgument", err)
	}
	if _, err := parseRuleArgs(strings.Repeat("-p ", maxRuleTokens+1)); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("too many args error = %v, want ErrInvalidArgument", err)
	}
}

func TestValidateRuleSpec(t *testing.T) {
	ok := [][]string{
		{"-p", "tcp", "--dport", "80", "-j", "ACCEPT"},
		{"-s", "10.0.0.0/8", "-d", "192.168.1.1", "-i", "eth0", "-o", "eth1", "-m", "state", "--state", "NEW"},
		{"-m", "comment", "--comment", "-t is not a table here"},
		{"-j", "LOG", "--log-prefix", "DROP: "},
	}
	for _, spec := range ok {
		if err := validateRuleSpec(spec); err != nil {
			t.Fatalf("validateRuleSpec(%v) unexpected error: %v", spec, err)
		}
	}
	bad := [][]string{
		{"-t", "nat"},
		{"-tfilter"},
		{"--table", "nat"},
		{"--table=nat"},
		{"-A", "INPUT"},
		{"-AINPUT"},
		{"--append=INPUT"},
		{"-I", "INPUT", "1"},
		{"-D", "INPUT", "1"},
		{"-F"},
		{"-X"},
		{"-P", "INPUT", "DROP"},
		{"-N", "EVIL"},
		{"-Z"},
	}
	for _, spec := range bad {
		if err := validateRuleSpec(spec); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("validateRuleSpec(%v) error = %v, want ErrInvalidArgument", spec, err)
		}
	}
}

func TestFilterChainRules(t *testing.T) {
	saved := strings.Join([]string{
		"*filter",
		":INPUT ACCEPT [0:0]",
		":FORWARD ACCEPT [0:0]",
		":DOCKER-USER - [0:0]",
		"-A INPUT -i lo -j ACCEPT",
		"-A INPUT -p tcp --dport 22 -j ACCEPT",
		"-A DOCKER-USER -j RETURN",
		"-A FORWARD -j DOCKER-USER",
		"COMMIT",
	}, "\n")
	got := filterChainRules(saved, "INPUT")
	want := []string{"-A INPUT -i lo -j ACCEPT", "-A INPUT -p tcp --dport 22 -j ACCEPT"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filterChainRules INPUT = %#v, want %#v", got, want)
	}
	got = filterChainRules(saved, "DOCKER-USER")
	want = []string{"-A DOCKER-USER -j RETURN"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filterChainRules DOCKER-USER = %#v, want %#v", got, want)
	}
	// "FORWARD " prefix chains must not leak into other chains.
	if got := filterChainRules(saved, "FORWA"); len(got) != 0 {
		t.Fatalf("filterChainRules FORWA = %#v, want empty", got)
	}
	if got := filterChainRules("*filter\nCOMMIT", "INPUT"); len(got) != 0 {
		t.Fatalf("filterChainRules no rules = %#v, want empty", got)
	}
}

func TestSelectRule(t *testing.T) {
	rules := []string{"first", "second"}
	for id, want := range map[int]string{1: "first", 2: "second"} {
		got, err := selectRule(rules, id)
		if err != nil || got != want {
			t.Fatalf("selectRule(%d) = %q, %v; want %q, nil", id, got, err, want)
		}
	}
	for _, id := range []int{0, -1, 3} {
		if _, err := selectRule(rules, id); !errors.Is(err, ErrRuleNotFound) {
			t.Fatalf("selectRule(%d) error = %v, want ErrRuleNotFound", id, err)
		}
	}
}

func TestGetRuleInfoRejectsInvalidIDWithoutExec(t *testing.T) {
	// These must fail validation before touching the (nonexistent) binaries.
	ipc := &IptablesV4CMD{binary: "does-not-exist-iptables", saveBinary: "does-not-exist-iptables-save", restoreBinary: "does-not-exist-iptables-restore"}
	for _, id := range []string{"0", "-1", "abc", ""} {
		if _, err := ipc.GetRuleInfo("filter", "INPUT", id); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("GetRuleInfo id=%q error = %v, want ErrInvalidArgument", id, err)
		}
	}
	if _, err := ipc.GetRuleInfo("bogus", "INPUT", "1"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("GetRuleInfo invalid table error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ipc.GetRuleInfo("filter", "INPUT;bad", "1"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("GetRuleInfo invalid chain error = %v, want ErrInvalidArgument", err)
	}
}

func TestInsertAppendReplaceValidation(t *testing.T) {
	ipc := &IptablesV4CMD{binary: "does-not-exist-iptables"}
	if err := ipc.InsertRule("filter", "INPUT", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("InsertRule empty args error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.InsertRule("filter", "INPUT", "-t nat"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("InsertRule table injection error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.AppendRule("evil", "INPUT", "-j ACCEPT"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("AppendRule invalid table error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.ReplaceRule("filter", "INPUT", "0", "-j ACCEPT"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("ReplaceRule invalid id error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.ReplaceRule("filter", "INPUT", "1", "-A OUTPUT -j ACCEPT"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("ReplaceRule mismatched chain error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ipc.Export("bogus", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Export invalid table error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.DeleteRule("filter", "INPUT", "0"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("DeleteRule id=0 error = %v, want ErrInvalidArgument", err)
	}
}

func TestImportSizeLimit(t *testing.T) {
	ipc := &IptablesV4CMD{restoreBinary: "does-not-exist-iptables-restore"}
	big := strings.Repeat("a", maxImportSize+1)
	if err := ipc.Import(big); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Import oversized error = %v, want ErrInvalidArgument", err)
	}
	if err := ipc.Import(""); err != nil {
		t.Fatalf("Import empty error = %v, want nil", err)
	}
}

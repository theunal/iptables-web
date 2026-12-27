/*
 *
 *  * Licensed to the Apache Software Foundation (ASF) under one or more
 *  * contributor license agreements.  See the NOTICE file distributed with
 *  * this work for additional information regarding copyright ownership.
 *  * The ASF licenses this file to You under the Apache License, Version 2.0
 *  * (the "License"); you may not use this file except in compliance with
 *  * the License.  You may obtain a copy of the License at
 *  *
 *  *     http://www.apache.org/licenses/LICENSE-2.0
 *  *
 *  * Unless required by applicable law or agreed to in writing, software
 *  * distributed under the License is distributed on an "AS IS" BASIS,
 *  * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  * See the License for the specific language governing permissions and
 *  * limitations under the License.
 *
 */

package iptables

import (
	"bytes"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"

	"github.com/theunal/iptables-web/utils"
)

type Protocol byte

const (
	ProtocolIPv4 Protocol = iota
	ProtocolIPv6
)

type IptablesV4CMD struct {
	binary        string
	saveBinary    string
	restoreBinary string
	protocol      Protocol
}

type option func(*IptablesV4CMD)

func newIptablesCommand(defaultProtocol Protocol, opt ...option) (*IptablesV4CMD, error) {
	ipc := &IptablesV4CMD{
		protocol: defaultProtocol,
	}
	for _, fn := range opt {
		fn(ipc)
	}

	switch ipc.protocol {
	case ProtocolIPv4:
		if len(ipc.binary) == 0 {
			ipc.binary = "iptables"
		}
		if len(ipc.saveBinary) == 0 {
			ipc.saveBinary = "iptables-save"
		}
		if len(ipc.restoreBinary) == 0 {
			ipc.restoreBinary = "iptables-restore"
		}
	case ProtocolIPv6:
		if len(ipc.binary) == 0 {
			ipc.binary = "ip6tables"
		}
		if len(ipc.saveBinary) == 0 {
			ipc.saveBinary = "ip6tables-save"
		}
		if len(ipc.restoreBinary) == 0 {
			ipc.restoreBinary = "ip6tables-restore"
		}
	default:
		return nil, fmt.Errorf("unsupported protocol: %d", ipc.protocol)
	}
	return ipc, nil
}

func NewIPV4(opt ...option) (*IptablesV4CMD, error) {
	return newIptablesCommand(ProtocolIPv4, opt...)
}

func WithProtocol(protocol Protocol) option {
	return func(ic *IptablesV4CMD) {
		ic.protocol = protocol
	}
}

func WithBinary(cmd string) option {
	return func(ic *IptablesV4CMD) {
		ic.binary = cmd
	}
}

func WithSaveBinary(cmd string) option {
	return func(ic *IptablesV4CMD) {
		ic.saveBinary = cmd
	}
}

func WithRestoreBinary(cmd string) option {
	return func(ic *IptablesV4CMD) {
		ic.restoreBinary = cmd
	}
}

func (i *IptablesV4CMD) Version() (string, error) {
	return i.iptables("--version")
}

func (i *IptablesV4CMD) ListRule(table, chain string) (map[string][]TableList, error) {
	table, err := normalizeTable(table)
	if err != nil {
		return nil, err
	}
	if err := validateChain(chain, false); err != nil {
		return nil, err
	}
	var str string
	if len(chain) == 0 {
		str, err = i.iptables("-t", table, "-nvL", "--line-numbers")
	} else {
		str, err = i.iptables("-t", table, "-L", chain, "-nv", "--line-numbers")
	}
	if err != nil {
		return nil, err
	}

	tl := map[string][]TableList{
		"system": make([]TableList, 0),
		"custom": make([]TableList, 0),
	}

	chains := utils.SplitAndTrimSpace(str, "\n\n")
	for k := range chains {
		column := []Column{}
		chainList := utils.SplitAndTrimSpace(chains[k], "\n")
		if len(chainList) == 0 {
			continue
		}
		if len(chainList) > 2 {
			column, err = parseColumn(chainList[2:])
			if err != nil {
				log.Println(err)
				continue
			}
		}

		stitle, err := parseSystemTitle(chainList[0])
		if err == nil {
			tl["system"] = append(tl["system"], SystemTable{
				SystemTitle: stitle,
				Column:      column,
			})
		} else {
			ctitle, err := parseCustomTitle(chainList[0])
			if err != nil {
				log.Println(err)
				continue
			}
			tl["custom"] = append(tl["custom"], CustomTable{
				CustomTitle: ctitle,
				Column:      column,
			})
		}
	}
	return tl, nil
}

func (i *IptablesV4CMD) FlushRule(table, chain string) error {
	if len(table) == 0 && len(chain) == 0 {
		var firstErr error
		for _, tbl := range []string{"raw", "mangle", "nat", "filter"} {
			if _, err := i.iptables("-t", tbl, "-F"); err != nil {
				log.Printf("FlushRule table=%s err=%v", tbl, err)
				if firstErr == nil {
					firstErr = err
				}
			}
		}
		return firstErr
	}

	if err := validateChain(chain, false); err != nil {
		return err
	}
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if len(chain) == 0 {
		_, err := i.iptables("-t", table, "-F")
		return err
	}
	_, err = i.iptables("-t", table, "-F", chain)
	return err
}

func (i *IptablesV4CMD) FlushMetrics(table, chain, id string) error {
	if len(id) > 0 {
		if len(table) == 0 || len(chain) == 0 {
			return fmt.Errorf("%w: FlushMetrics requires table, chain and id", ErrInvalidArgument)
		}
		table, err := normalizeTable(table)
		if err != nil {
			return err
		}
		if err := validateChain(chain, true); err != nil {
			return err
		}
		idNum, err := parseRuleID(id)
		if err != nil {
			return err
		}
		_, err = i.iptables("-t", table, "-Z", chain, strconv.Itoa(idNum))
		return err
	}

	if len(table) == 0 && len(chain) == 0 {
		var firstErr error
		for _, tbl := range []string{"raw", "mangle", "nat", "filter"} {
			if _, err := i.iptables("-t", tbl, "-Z"); err != nil {
				log.Printf("FlushMetrics table=%s err=%v", tbl, err)
				if firstErr == nil {
					firstErr = err
				}
			}
		}
		return firstErr
	}

	if err := validateChain(chain, false); err != nil {
		return err
	}
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if len(chain) == 0 {
		_, err := i.iptables("-t", table, "-Z")
		return err
	}
	_, err = i.iptables("-t", table, "-Z", chain)
	return err
}

func (i *IptablesV4CMD) DeleteRule(table, chain, id string) error {
	if len(table) == 0 || len(chain) == 0 || len(id) == 0 {
		return fmt.Errorf("%w: table, chain and id are required", ErrInvalidArgument)
	}
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if err := validateChain(chain, true); err != nil {
		return err
	}
	idNum, err := parseRuleID(id)
	if err != nil {
		return err
	}
	_, err = i.iptables("-t", table, "-D", chain, strconv.Itoa(idNum))
	return err
}

func (i *IptablesV4CMD) ListExec(table, chain string) (string, error) {
	table, err := normalizeTable(table)
	if err != nil {
		return "", err
	}
	if err := validateChain(chain, false); err != nil {
		return "", err
	}
	str, err := i.iptablesSave("-t", table)
	if err != nil {
		log.Println("ListExec:", err)
		return "", err
	}
	if len(chain) == 0 {
		return str, nil
	}
	return strings.Join(filterChainRules(str, chain), "\n"), nil
}

func (i *IptablesV4CMD) Exec(param ...string) (string, error) {
	args := make([]string, 0, len(param))
	for _, p := range param {
		p = strings.TrimSpace(p)
		if len(p) == 0 {
			continue
		}
		if len(p) > maxTokenLength {
			return "", fmt.Errorf("%w: command argument is too long", ErrInvalidArgument)
		}
		args = append(args, p)
	}
	if len(args) > maxRuleTokens {
		return "", fmt.Errorf("%w: too many command arguments", ErrInvalidArgument)
	}
	if len(args) == 0 {
		return "", nil
	}
	return i.iptables(args...)
}

func (i *IptablesV4CMD) GetRuleInfo(table, chain, id string) (string, error) {
	if len(table) == 0 || len(chain) == 0 || len(id) == 0 {
		return "", fmt.Errorf("%w: table, chain and id are required", ErrInvalidArgument)
	}
	table, err := normalizeTable(table)
	if err != nil {
		return "", err
	}
	if err := validateChain(chain, true); err != nil {
		return "", err
	}
	idNum, err := parseRuleID(id)
	if err != nil {
		return "", err
	}
	s, err := i.iptablesSave("-t", table)
	if err != nil {
		return "", err
	}
	list := filterChainRules(s, chain)
	return selectRule(list, idNum)
}

// selectRule returns the id-th (1-based) rule line from a filtered list.
func selectRule(rules []string, id int) (string, error) {
	if id < 1 || id > len(rules) {
		return "", fmt.Errorf("%w: rule id %d", ErrRuleNotFound, id)
	}
	return rules[id-1], nil
}

func (i *IptablesV4CMD) InsertRule(table, chain, ruleArgs string) error {
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if err := validateChain(chain, true); err != nil {
		return err
	}
	tokens, err := parseRuleArgs(ruleArgs)
	if err != nil {
		return err
	}
	if err := validateRuleSpec(tokens); err != nil {
		return err
	}
	args := append([]string{"-t", table, "-I", chain}, tokens...)
	_, err = i.iptables(args...)
	return err
}

func (i *IptablesV4CMD) AppendRule(table, chain, ruleArgs string) error {
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if err := validateChain(chain, true); err != nil {
		return err
	}
	tokens, err := parseRuleArgs(ruleArgs)
	if err != nil {
		return err
	}
	if err := validateRuleSpec(tokens); err != nil {
		return err
	}
	args := append([]string{"-t", table, "-A", chain}, tokens...)
	_, err = i.iptables(args...)
	return err
}

func (i *IptablesV4CMD) ReplaceRule(table, chain, id, rule string) error {
	table, err := normalizeTable(table)
	if err != nil {
		return err
	}
	if err := validateChain(chain, true); err != nil {
		return err
	}
	idNum, err := parseRuleID(id)
	if err != nil {
		return err
	}
	tokens, err := parseRuleArgs(rule)
	if err != nil {
		return err
	}
	if len(tokens) >= 2 && (tokens[0] == "-A" || tokens[0] == "--append") {
		if tokens[1] != chain {
			return fmt.Errorf("%w: rule belongs to chain %q, not %q", ErrInvalidArgument, tokens[1], chain)
		}
		tokens = tokens[2:]
		if len(tokens) == 0 {
			return fmt.Errorf("%w: rule arguments are required", ErrInvalidArgument)
		}
	}
	if err := validateRuleSpec(tokens); err != nil {
		return err
	}
	args := append([]string{"-t", table, "-R", chain, strconv.Itoa(idNum)}, tokens...)
	_, err = i.iptables(args...)
	return err
}

func (i *IptablesV4CMD) FlushEmptyCustomChain() error {
	var firstErr error
	for _, tbl := range []string{"raw", "mangle", "nat", "filter"} {
		if _, err := i.iptables("-t", tbl, "-X"); err != nil {
			log.Printf("FlushEmptyCustomChain table=%s err=%v", tbl, err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (i *IptablesV4CMD) Export(table, chain string) (string, error) {
	if err := validateChain(chain, false); err != nil {
		return "", err
	}
	args := make([]string, 0, 2)
	if len(table) > 0 {
		normalized, err := normalizeTable(table)
		if err != nil {
			return "", err
		}
		args = append(args, "-t", normalized)
	}
	saved, err := i.iptablesSave(args...)
	if err != nil {
		return "", err
	}
	if len(chain) == 0 {
		return saved, nil
	}
	return strings.Join(filterChainRules(saved, chain), "\n"), nil
}

func (i *IptablesV4CMD) Import(rule string) error {
	if len(rule) == 0 {
		return nil
	}
	if len(rule) > maxImportSize {
		return fmt.Errorf("%w: import payload exceeds %d bytes", ErrInvalidArgument, maxImportSize)
	}
	_, err := i.iptablesRestore(rule)
	return err
}

func withWaitFlag(args []string) []string {
	isVersion := len(args) == 1 && (args[0] == "--version" || args[0] == "-V")
	hasWait := len(args) > 0 && (args[0] == "-w" || args[0] == "--wait")
	if isVersion || hasWait {
		return args
	}
	return append([]string{"-w"}, args...)
}

func (i *IptablesV4CMD) iptables(args ...string) (string, error) {
	args = withWaitFlag(args)
	out, err := runCommand(i.binary, args...)
	if err != nil {
		return "", fmt.Errorf("exec: [%s %s] err: %v", i.binary, strings.Join(args, " "), err)
	}
	return out, nil
}

func (i *IptablesV4CMD) iptablesSave(args ...string) (string, error) {
	out, err := runCommand(i.saveBinary, args...)
	if err != nil {
		log.Println("iptables-save:", err)
		return "", fmt.Errorf("exec: [%s %s] err: %s", i.saveBinary, strings.Join(args, " "), err)
	}
	return out, nil
}

func (i *IptablesV4CMD) iptablesRestore(rule string) (string, error) {
	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(i.restoreBinary, "-w")
	cmd.Stdin = strings.NewReader(rule)
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		log.Println("iptables-restore:", err)
		return "", fmt.Errorf("exec: [%s] err: %s", i.restoreBinary, strings.TrimSpace(errBuf.String()))
	}
	return strings.TrimSpace(outBuf.String()), nil
}

func runCommand(binary string, args ...string) (string, error) {
	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(binary, args...)
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(outBuf.String()), nil
}

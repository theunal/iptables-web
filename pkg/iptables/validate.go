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
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/theunal/iptables-web/utils"
)

var (
	// ErrInvalidArgument marks user supplied arguments that failed validation.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrRuleNotFound is returned when a requested rule number does not exist.
	ErrRuleNotFound = errors.New("rule not found")

	allowedTables = map[string]struct{}{
		"raw":    {},
		"mangle": {},
		"nat":    {},
		"filter": {},
	}
	chainNameRegex = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)
)

const (
	maxRuleTokens  = 128
	maxTokenLength = 4096
	maxImportSize  = 4 << 20
	maxRuleID      = 1000000
)

func normalizeTable(table string) (string, error) {
	if table == "" {
		return "filter", nil
	}
	if _, ok := allowedTables[table]; !ok {
		return "", fmt.Errorf("%w: unsupported table %q", ErrInvalidArgument, table)
	}
	return table, nil
}

func validateChain(chain string, required bool) error {
	if chain == "" {
		if required {
			return fmt.Errorf("%w: chain is required", ErrInvalidArgument)
		}
		return nil
	}
	if !chainNameRegex.MatchString(chain) {
		return fmt.Errorf("%w: invalid chain name %q", ErrInvalidArgument, chain)
	}
	return nil
}

func parseRuleID(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n < 1 || n > maxRuleID {
		return 0, fmt.Errorf("%w: invalid rule id %q", ErrInvalidArgument, id)
	}
	return n, nil
}

func parseRuleArgs(input string) ([]string, error) {
	tokens, err := utils.SplitArgs(input)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidArgument, err)
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("%w: rule arguments are required", ErrInvalidArgument)
	}
	if len(tokens) > maxRuleTokens {
		return nil, fmt.Errorf("%w: too many rule arguments", ErrInvalidArgument)
	}
	for _, token := range tokens {
		if len(token) > maxTokenLength {
			return nil, fmt.Errorf("%w: rule argument is too long", ErrInvalidArgument)
		}
	}
	return tokens, nil
}

// validateRuleSpec rejects action flags that belong to the operation itself so
// that insert/append/replace endpoints cannot silently switch table, chain, or
// operation type. Attached short-option values (-tfilter) and long options in
// --option=value form are rejected as well.
func validateRuleSpec(tokens []string) error {
	for _, token := range tokens {
		if !strings.HasPrefix(token, "-") {
			continue
		}
		if strings.HasPrefix(token, "--") {
			name := token
			if idx := strings.IndexByte(name, '='); idx >= 0 {
				name = name[:idx]
			}
			switch name {
			case "--table", "--append", "--insert", "--replace", "--delete",
				"--flush", "--delete-chain", "--policy", "--new-chain",
				"--rename-chain", "--zero":
				return fmt.Errorf("%w: rule arguments must not contain %q", ErrInvalidArgument, token)
			}
			continue
		}
		if len(token) > 1 && !strings.ContainsAny(token, " \t\r\n") {
			switch token[1] {
			case 't', 'A', 'I', 'R', 'D', 'F', 'X', 'P', 'N', 'E', 'Z':
				return fmt.Errorf("%w: rule arguments must not contain %q", ErrInvalidArgument, token)
			}
		}
	}
	return nil
}

func filterChainRules(ruleText, chain string) []string {
	lines := utils.SplitAndTrimSpace(ruleText, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "-A" || fields[0] == "--append") && fields[1] == chain {
			out = append(out, line)
		}
	}
	return out
}

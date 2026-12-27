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

package utils

import (
	"errors"
	"strings"
	"unicode"
)

// SplitArgs splits a command line into arguments. It supports single and
// double quotes and backslash escaping, but never invokes a shell.
func SplitArgs(input string) ([]string, error) {
	args := make([]string, 0, 8)
	var b strings.Builder
	var quote rune
	escape := false
	inToken := false

	for _, r := range input {
		if r == 0 {
			return nil, errors.New("NUL byte is not allowed")
		}
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return nil, errors.New("control characters are not allowed")
		}
		if escape {
			b.WriteRune(r)
			escape = false
			inToken = true
			continue
		}
		if quote != 0 {
			switch {
			case r == '\\' && quote == '"':
				escape = true
			case r == quote:
				quote = 0
			default:
				b.WriteRune(r)
			}
			inToken = true
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case r == '\\':
			escape = true
			inToken = true
		case unicode.IsSpace(r):
			if inToken {
				args = append(args, b.String())
				b.Reset()
				inToken = false
			}
		default:
			b.WriteRune(r)
			inToken = true
		}
	}
	if escape {
		return nil, errors.New("dangling escape character")
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if inToken {
		args = append(args, b.String())
	}
	return args, nil
}

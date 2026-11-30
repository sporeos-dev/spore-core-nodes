// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"unicode/utf8"
)

// appendPipelineMetadata keeps automatically added request fields on the
// first stage, where the hub expects the pipeline handle to be declared.
func appendPipelineMetadata(raw, metadata string) string {
	pipe := firstPipelinePipe(raw)
	if pipe < 0 {
		return strings.TrimRight(raw, " \t\r\n") + " " + metadata
	}
	return strings.TrimRight(raw[:pipe], " \t\r\n") + " " + metadata + " " + raw[pipe:]
}

func firstPipelinePipe(raw string) int {
	var quote rune
	var delimiters []rune
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRuneInString(raw[i:])
		if quote != 0 {
			if quote == '"' && r == '\\' && i+size < len(raw) {
				_, escapedSize := utf8.DecodeRuneInString(raw[i+size:])
				i += size + escapedSize
				continue
			}
			if r == quote {
				quote = 0
			}
			i += size
			continue
		}

		switch r {
		case '"', '\'':
			quote = r
		case '[', '{':
			delimiters = append(delimiters, r)
		case ']', '}':
			if len(delimiters) > 0 &&
				((r == ']' && delimiters[len(delimiters)-1] == '[') ||
					(r == '}' && delimiters[len(delimiters)-1] == '{')) {
				delimiters = delimiters[:len(delimiters)-1]
			}
		case '|':
			if len(delimiters) == 0 {
				return i
			}
		}
		i += size
	}
	return -1
}

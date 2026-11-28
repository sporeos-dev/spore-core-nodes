// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type streamOutput struct {
	writer io.Writer
	color  bool
	colors streamColors
}

func (s *streamOutput) write(text, color string) error {
	if text == "" {
		return nil
	}
	if s.color {
		_, err := fmt.Fprint(s.writer, color, text, "\033[0m")
		return err
	}
	_, err := fmt.Fprint(s.writer, text)
	return err
}

func (s *streamOutput) flush(slot streamColor) error {
	if slot.pending == "" {
		return nil
	}
	return s.write(strings.ToValidUTF8(slot.pending, "\xef\xbf\xbd"), slot.color)
}

func (s *streamOutput) open(key streamKey) (*streamColor, error) {
	slot, evicted := s.colors.open(key)
	return slot, s.flush(evicted)
}

func (s *streamOutput) chunk(key streamKey, text string) error {
	slot, err := s.open(key)
	if err != nil {
		return err
	}
	if !s.color {
		return s.write(text, slot.color)
	}
	text = slot.pending + text
	slot.pending = ""
	for i := 0; i < len(text); {
		if !utf8.FullRuneInString(text[i:]) {
			slot.pending = text[i:]
			text = text[:i]
			break
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		i += size
	}
	return s.write(text, slot.color)
}

func (s *streamOutput) close(key streamKey) error {
	return s.flush(s.colors.close(key))
}

func (s *streamOutput) finish() error {
	for i := range s.colors.slots {
		if err := s.flush(s.colors.slots[i]); err != nil {
			return err
		}
		s.colors.slots[i] = streamColor{}
	}
	return nil
}

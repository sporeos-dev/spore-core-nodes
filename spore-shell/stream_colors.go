// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

var streamPalette = [...]string{
	"\033[38;5;159m", // light cyan
	"\033[38;5;218m", // light pink
	"\033[38;5;229m", // light yellow
	"\033[38;5;157m", // light green
	"\033[38;5;223m", // light orange
	"\033[38;5;183m", // light purple
}

type streamColor struct {
	key       streamKey
	color     string
	pending   string
	active    bool
	closed    bool
	announced bool
}

type streamColors struct {
	slots     [128]streamColor
	nextSlot  int
	nextColor int
}

func (s *streamColors) find(key streamKey) *streamColor {
	for i := range s.slots {
		if s.slots[i].active && s.slots[i].key == key {
			return &s.slots[i]
		}
	}
	return nil
}

func (s *streamColors) open(key streamKey) (*streamColor, streamColor) {
	if slot := s.find(key); slot != nil {
		return slot, streamColor{}
	}
	index := s.nextSlot
	for i := range s.slots {
		candidate := (s.nextSlot + i) % len(s.slots)
		if !s.slots[candidate].active {
			index = candidate
			break
		}
	}
	evicted := s.slots[index]
	s.slots[index] = streamColor{key: key, color: streamPalette[s.nextColor], active: true}
	s.nextSlot = (index + 1) % len(s.slots)
	s.nextColor = (s.nextColor + 1) % len(streamPalette)
	return &s.slots[index], evicted
}

func (s *streamColors) close(key streamKey) streamColor {
	if slot := s.find(key); slot != nil {
		closed := *slot
		*slot = streamColor{}
		return closed
	}
	return streamColor{}
}

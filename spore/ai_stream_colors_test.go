// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestStreamColorsFollowFieldsAndReset(t *testing.T) {
	var out bytes.Buffer
	streams := streamOutput{writer: &out, color: true}
	first := streamKey{"h", "output"}
	second := streamKey{"h", "log"}
	if _, err := streams.open(first); err != nil {
		t.Fatal(err)
	}
	if _, err := streams.open(second); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("opening fields wrote output")
	}
	for _, event := range []struct {
		key  streamKey
		text string
	}{{first, "one"}, {second, "two"}, {first, "three"}} {
		if err := streams.chunk(event.key, event.text); err != nil {
			t.Fatal(err)
		}
	}
	want := "\033[91mone\033[0m\033[92mtwo\033[0m\033[91mthree\033[0m"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if err := streams.close(first); err != nil {
		t.Fatal(err)
	}
	if streams.colors.find(first) != nil || streams.colors.find(second) == nil {
		t.Fatal("closing a field did not release only that field")
	}
	if err := streams.chunk(first, "again"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "\033[93magain\033[0m") {
		t.Fatalf("reopened field did not get the next color: %q", out.String())
	}
}

func TestStreamColorsPreserveSplitUTF8AndFlushOnClose(t *testing.T) {
	var out bytes.Buffer
	streams := streamOutput{writer: &out, color: true}
	key := streamKey{"h", "output"}
	if err := streams.chunk(key, "\xc3"); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("incomplete UTF-8 was written early")
	}
	if err := streams.chunk(key, "\xa9\xc3"); err != nil {
		t.Fatal(err)
	}
	if err := streams.close(key); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "\033[91mé\033[0m\033[91m�\033[0m"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestStreamColorsEvictionFlushesIncompleteText(t *testing.T) {
	var out bytes.Buffer
	streams := streamOutput{writer: &out, color: true}
	first := streamKey{"h0", "output"}
	if err := streams.chunk(first, "\xc3"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= len(streams.colors.slots); i++ {
		if _, err := streams.open(streamKey{fmt.Sprintf("h%d", i), "output"}); err != nil {
			t.Fatal(err)
		}
	}
	if streams.colors.find(first) != nil {
		t.Fatal("oldest field was not evicted")
	}
	if got, want := out.String(), "\033[91m�\033[0m"; got != want {
		t.Fatalf("eviction output = %q, want %q", got, want)
	}
}

// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func TestStreamFieldCloseFlushesOnlyItsPendingText(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	streamDisplay = streamColors{}
	waitingForInput = false
	t.Cleanup(func() {
		os.Stdout = old
		r.Close()
		w.Close()
		streamDisplay = streamColors{}
		streamAtPrompt = false
	})
	openStreamField("h", "output")
	openStreamField("h", "log")
	first := streamDisplay.find(streamKey{"h", "output"})
	second := streamDisplay.find(streamKey{"h", "log"})
	if first == nil || second == nil || first.color == second.color {
		t.Fatal("fields did not receive distinct colors")
	}
	printStreamChunk("h", "output", "\xc3")
	closeStreamField("h", "log")
	if streamDisplay.find(streamKey{"h", "output"}) == nil {
		t.Fatal("closing another field removed the pending field")
	}
	closeStreamField("h", "output")
	if streamDisplay.find(streamKey{"h", "output"}) != nil {
		t.Fatal("closed field was not released")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\r\033[K  [stream] ~h output\r\n�\r\n"; string(got) != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestStreamColorReuseFlushesEvictedPendingText(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	streamDisplay = streamColors{}
	waitingForInput = false
	t.Cleanup(func() {
		os.Stdout = old
		r.Close()
		w.Close()
		streamDisplay = streamColors{}
		streamAtPrompt = false
	})
	openStreamField("h0", "output")
	printStreamChunk("h0", "output", "\xc3")
	for i := 1; i <= len(streamDisplay.slots); i++ {
		openStreamField(fmt.Sprintf("h%d", i), "output")
	}
	if streamDisplay.find(streamKey{"h0", "output"}) != nil {
		t.Fatal("oldest field was not evicted")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\r\033[K  [stream] ~h0 output\r\n�\r\n"; string(got) != want {
		t.Fatalf("eviction output = %q, want %q", got, want)
	}
}

func TestStreamColorResetsBeforePrompt(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	waitingForInput = true
	currentPrompt = "> "
	inputBuf = []rune("typing")
	inputCursor = len(inputBuf)
	streamAtPrompt = false
	t.Cleanup(func() {
		os.Stdout = old
		r.Close()
		w.Close()
		waitingForInput = false
		currentPrompt = ""
		inputBuf = nil
		inputCursor = 0
		streamAtPrompt = false
	})
	printStreamText(streamKey{"h", "output"}, "hello", "\033[91m", true)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\r\033[K  [stream] ~h output\r\n\033[91mhello\033[0m\r\n> typing"; string(got) != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if strings.Contains(string(got), "\033[91m> ") {
		t.Fatal("prompt inherited stream color")
	}
}

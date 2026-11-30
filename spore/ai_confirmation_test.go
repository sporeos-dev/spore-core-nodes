package main

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sporeos-dev/spore-client-libs/spore_go/request"
)

func TestConfirmationResponse(t *testing.T) {
	for _, tt := range []struct {
		name, answer, want string
	}{
		{"yes", "y\n", "yes"},
		{"normalized yes", " YES \r\n", "yes"},
		{"no", "n\n", "no"},
		{"default no", "\n", "no"},
		{"other input", "maybe\n", "no"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := request.New(appId+".io.confirm", "confirm1").
				WithArg("body", "Continue?").
				WithArg("lines", `["A, B", 'C', "say \"yes\", then wait"]`)
			var output bytes.Buffer
			resp, rerr := confirmationResponse(r, bufio.NewReader(strings.NewReader(tt.answer)), &output, true)
			if rerr != nil {
				t.Fatal(rerr.What())
			}
			if resp.Command() != r.Command() || resp.Handle() != r.Handle() ||
				!resp.Flag(tt.want) || resp.Flag("yes") == resp.Flag("no") {
				t.Fatalf("unexpected response: %s", resp.Serialize())
			}
			want := "\n  Continue?\n    A, B\n    C\n    say \"yes\", then wait\n  [respond][y/N]>: "
			if output.String() != want {
				t.Fatalf("prompt = %q, want %q", output.String(), want)
			}
		})
	}
}

func TestConfirmationNoninteractiveDoesNotReadApproval(t *testing.T) {
	input := bufio.NewReader(strings.NewReader("yes\n"))
	var output bytes.Buffer
	r := request.New(appId+".io.confirm", "confirm2").WithArg("body", "Continue?")
	resp, rerr := confirmationResponse(r, input, &output, false)
	if resp != nil || rerr == nil || !strings.Contains(rerr.What(), "stdin is not a terminal") {
		t.Fatal("noninteractive confirmation did not return an error")
	}
	if rerr.Command() != r.Command() || rerr.Handle() != r.Handle() || !rerr.Flag("node_error") {
		t.Fatalf("unexpected error: %s", rerr.Serialize())
	}
	answer, err := input.ReadString('\n')
	if err != nil || answer != "yes\n" || output.Len() != 0 {
		t.Fatal("noninteractive confirmation consumed input or printed a prompt")
	}
}

type confirmationFailWriter struct{}

func (confirmationFailWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestConfirmationFailuresNeverApprove(t *testing.T) {
	for _, answer := range []string{"", "yes"} {
		r := request.New("io.confirm", "h").WithArg("body", "Continue?")
		resp, rerr := confirmationResponse(r, bufio.NewReader(strings.NewReader(answer)), &bytes.Buffer{}, true)
		if resp != nil || rerr == nil || !strings.Contains(rerr.What(), "could not read confirmation") {
			t.Fatalf("EOF with input %q did not return an error", answer)
		}
	}
	r := request.New("io.confirm", "h").WithArg("body", "Continue?")
	resp, rerr := confirmationResponse(r, bufio.NewReader(strings.NewReader("yes\n")), confirmationFailWriter{}, true)
	if resp != nil || rerr == nil || !strings.Contains(rerr.What(), "could not display confirmation") {
		t.Fatal("output failure did not return an error")
	}
}

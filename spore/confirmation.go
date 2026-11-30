// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sporeos-dev/spore-client-libs/spore_go/request"
	"github.com/sporeos-dev/spore-client-libs/spore_go/response"
)

func confirmationResponse(r *request.Request, input *bufio.Reader, output io.Writer, interactive bool) (*response.Response, *response.ResponseError) {
	fail := func(what string) (*response.Response, *response.ResponseError) {
		return nil, response.Error(r.Command(), r.Handle(), "Generic", what).WithFlag("node_error")
	}
	if r.Command() != "io.confirm" && r.Command() != appId+".io.confirm" {
		return fail("unsupported command: " + r.Command())
	}
	if !interactive {
		return fail("confirmation requires interactive terminal input; stdin is not a terminal")
	}

	lines := []string{"", "  " + r.ArgIf("body", "")}
	if raw, ok := r.Arg("lines"); ok {
		raw = strings.TrimSpace(raw)
		if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
			return fail("confirmation lines must be an array")
		}
		for _, item := range splitArgs(raw[1 : len(raw)-1]) {
			item = strings.TrimSpace(item)
			if strings.HasPrefix(item, "\"") {
				decoded, err := strconv.Unquote(item)
				if err != nil {
					return fail("invalid confirmation line: " + err.Error())
				}
				item = decoded
			} else if len(item) >= 2 && strings.HasPrefix(item, "'") && strings.HasSuffix(item, "'") {
				item = item[1 : len(item)-1]
			}
			lines = append(lines, "    "+item)
		}
	}
	if _, err := fmt.Fprint(output, strings.Join(lines, "\n"), "\n  [respond][y/N]>: "); err != nil {
		return fail("could not display confirmation: " + err.Error())
	}
	answer, err := input.ReadString('\n')
	if err != nil {
		return fail("could not read confirmation: " + err.Error())
	}
	flag := "no"
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		flag = "yes"
	}
	return response.New(r.Command(), r.Handle()).WithFlag(flag), nil
}

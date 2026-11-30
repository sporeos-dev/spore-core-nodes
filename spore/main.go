// Copyright 2026 Matt Harrison
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	spore "github.com/sporeos-dev/spore-client-libs/spore_go"
	"github.com/sporeos-dev/spore-client-libs/spore_go/request"
	"github.com/sporeos-dev/spore-client-libs/spore_go/response"
	"golang.org/x/term"
)

const appId = "dev.sporeos.spore"

func main() {
	args := os.Args[1:]

	// "help" subcommand → print usage.
	if args[0] == "help" {
		printHelp()
		return
	}

	// "open <node-id>" subcommand → run node in the foreground of this terminal.
	if args[0] == "open" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: spore open <node-id>")
			os.Exit(1)
		}
		runNode(args[1])
		return
	}

	cmd := strings.Join(args, " ")

	// subscribe/unsubscribe require a persistent connection — block them here.
	if args[0] == "dev.sporeos.SPORE.topic.subscribe" ||
		strings.HasSuffix(args[0], ".dev.sporeos.SPORE.topic.subscribe") ||
		args[0] == "dev.sporeos.SPORE.topic.unsubscribe" ||
		strings.HasSuffix(args[0], ".dev.sporeos.SPORE.topic.unsubscribe") {
		fmt.Fprintln(os.Stderr, "error: subscribe and unsubscribe require a persistent connection; use spore-shell instead")
		os.Exit(1)
	}

	metadata := ""
	// append working directory
	cwd, err := os.Getwd()
	if err == nil {
		metadata += "cwd=" + strconv.Quote(cwd)
	}

	// Auto-generate a handle if none was supplied.
	hasHandle := false
	for _, arg := range args {
		if strings.HasPrefix(arg, "~") {
			hasHandle = true
			break
		}
	}
	if !hasHandle {
		if metadata != "" {
			metadata += " "
		}
		metadata += fmt.Sprintf("~s%04x", rand.Intn(0x10000))
	}
	if metadata != "" {
		cmd = appendPipelineMetadata(cmd, metadata)
	}

	client := spore.New(appId).WithDefaultErrorHandler()

	if err := client.Connect(); err != nil {
		fmt.Fprintln(os.Stderr, "connection failed:", err.Error())
		os.Exit(1)
	}
	defer client.Disconnect()

	isErr := false
	confirmationInput := bufio.NewReader(os.Stdin)
	client.OnRequest(func(r *request.Request) {
		resp, rerr := confirmationResponse(r, confirmationInput, os.Stderr, term.IsTerminal(int(os.Stdin.Fd())))
		var err error
		if rerr != nil {
			isErr = true
			fmt.Fprintln(os.Stderr, "confirmation failed:", rerr.What())
			err = client.SendResponseError(rerr)
		} else {
			err = client.SendResponse(resp)
		}
		if err != nil {
			isErr = true
			fmt.Fprintln(os.Stderr, "confirmation response failed:", err)
			client.Disconnect()
		}
	})
	streams := streamOutput{writer: os.Stdout, color: term.IsTerminal(int(os.Stdout.Fd()))}
	reportStreamError := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "stream output failed:", err)
			isErr = true
		}
	}
	if client.OnStreamOpen(func(stream spore.IStreamOpen) {
		_, err := streams.open(streamKey{stream.Handle(), stream.Field()})
		reportStreamError(err)
	}) == nil {
		fmt.Fprintln(os.Stderr, "failed to register stream open handler")
		os.Exit(1)
	}
	if client.OnStream(func(stream spore.IStream) {
		reportStreamError(streams.chunk(streamKey{stream.Handle(), stream.Field()}, stream.Text()))
	}) == nil {
		fmt.Fprintln(os.Stderr, "failed to register stream handler")
		os.Exit(1)
	}
	if client.OnStreamClose(func(stream spore.IStreamClose) {
		reportStreamError(streams.close(streamKey{stream.Handle(), stream.Field()}))
	}) == nil {
		fmt.Fprintln(os.Stderr, "failed to register stream close handler")
		os.Exit(1)
	}
	client.OnResponse(func(resp *response.Response, rerr *response.ResponseError) {
		if rerr != nil {
			isErr = true
		}
		printResponse(resp, rerr)
		client.Disconnect()
	})

	err = client.SendRaw(cmd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err.Error())
		os.Exit(1)
	}

	client.Listen()
	reportStreamError(streams.finish())

	if isErr {
		os.Exit(1)
	}
}

// printHelp prints usage information for the spore tool.
func printHelp() {
	fmt.Println()
	fmt.Println("Usage: spore <subcommand> [args]")
	fmt.Println()
	fmt.Println("  open <node-id>   Run a node in the foreground of this terminal")
	fmt.Println("  help             Show this help")
	fmt.Println()
}

// runNode queries the hub for a node's executable path and runs it in the foreground.
func runNode(nodeID string) {
	if runtime.GOOS == "windows" {
		fmt.Fprintf(os.Stderr, "\"spore open %s\" is not supported on Windows. Open interactive Spore nodes from the Start menu.\n", nodeID)
		os.Exit(1)
	}

	client := spore.New(appId).
		WithDefaultErrorHandler()

	if err := client.Connect(); err != nil {
		fmt.Fprintln(os.Stderr, "connection failed:", err.Error())
		os.Exit(1)
	}
	exeChan := make(chan string, 1)

	client.OnResponse(func(resp *response.Response, rerr *response.ResponseError) {
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "could not resolve node %q: %s\n", nodeID, rerr.What())
			client.Disconnect()
			os.Exit(1)
		}

		exe, ok := resp.Arg("path")
		if !ok || strings.TrimSpace(exe) == "" {
			fmt.Fprintf(os.Stderr, "hub returned no binary path for %s\n", nodeID)
			client.Disconnect()
			os.Exit(1)
		}
		exeChan <- exe
	})

	go func() {
		err := client.Listen()
		if err != nil {
			fmt.Fprintln(os.Stderr, "listen failed:", err.Error())
			client.Disconnect()
			os.Exit(1)
		}
	}()

	err := client.SendRaw(fmt.Sprintf("dev.sporeos.SPORE.node.path node=%s ~s%04x", strconv.Quote(nodeID), rand.Intn(0x10000)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "send failed:", err.Error())
		client.Disconnect()
		os.Exit(1)
	}

	select {
	case exe := <-exeChan:
		client.Disconnect()
		args := []string{nodeID}
		if err := syscall.Exec(exe, args, os.Environ()); err != nil {
			fmt.Fprintln(os.Stderr, "exec failed:", err.Error())
			client.Disconnect()
			os.Exit(1)
		}
	case <-time.After(5 * time.Second):
		fmt.Fprintf(os.Stderr, "timed out waiting for response\n")
		client.Disconnect()
		os.Exit(1)
	}
}

// printResponse writes a formatted response to stdout.
func printResponse(resp *response.Response, rerr *response.ResponseError) {
	var handle, subject, capture string

	if rerr != nil {
		handle = rerr.Handle()
		subject = rerr.Command()
		capture = rerr.ArgIf("capture", "")
	} else if resp != nil {
		handle = resp.Handle()
		subject = resp.Command()
		capture = resp.ArgIf("capture", "")
	}

	handleStr := ""
	if handle != "" {
		handleStr = " ~" + handle
	}

	fmt.Println()
	switch {
	case rerr != nil:
		origin := ""
		switch {
		case rerr.Flag("node_error"):
			origin = "node_error"
		case rerr.Flag("spore_error"):
			origin = "spore_error"
		case rerr.Flag("cast_error"):
			origin = "cast_error"
		case rerr.Flag("capture_error"):
			origin = "capture_error"
		}
		fmt.Fprintf(os.Stderr, "  [error]%s\n", handleStr)
		fmt.Fprintf(os.Stderr, "  %s // %s\n", subject, capture)
		fmt.Fprintln(os.Stderr, "  ----------")
		for _, l := range wrapKeyValue("  ", "code", rerr.Code()) {
			fmt.Fprintln(os.Stderr, l)
		}
		for _, l := range wrapKeyValue("  ", "what", rerr.What()) {
			fmt.Fprintln(os.Stderr, l)
		}
		var details []string
		for _, key := range rerr.Args() {
			if key == "code" || key == "what" || key == "capture" || key == "cast" {
				continue
			}
			value, _ := rerr.Arg(key)
			if strings.Contains(value, "\n") {
				details = append(details, "  "+key+":")
				for _, line := range strings.Split(value, "\n") {
					details = append(details, "    "+line)
				}
			} else {
				details = append(details, wrapKeyValue("  ", key, value)...)
			}
		}
		if origin != "" {
			details = append(details, "  origin: "+origin)
		}
		for _, flag := range rerr.Flags() {
			if flag == "error" || flag == origin {
				continue
			}
			details = append(details, "  "+flag)
		}
		if len(details) > 0 {
			fmt.Fprintln(os.Stderr, "  ----------")
			for _, line := range details {
				fmt.Fprintln(os.Stderr, line)
			}
		}

	case resp != nil && resp.Flag("cancelled"):
		fmt.Printf("  [cancelled]%s\n", handleStr)
		fmt.Printf("  %s // %s\n", subject, capture)

	case resp != nil && resp.Flag("ok"):
		fmt.Printf("  [ok]%s\n", handleStr)
		fmt.Printf("  %s // %s\n", subject, capture)
		args := parseRespArgs(resp)
		if len(args) > 0 {
			fmt.Println("  ----------")
			keys := make([]string, 0, len(args))
			for k := range args {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				isComplex, singleVal, valLines, _ := parseValue(args[k], "    ")
				if isComplex {
					fmt.Println("  " + k + ":")
					for _, line := range valLines {
						fmt.Println(line)
					}
				} else {
					for _, l := range wrapKeyValue("  ", k, singleVal) {
						fmt.Println(l)
					}
				}
			}
		}

	}
	fmt.Println()
}

// parseRespArgs extracts decoded, non-reserved response arguments.
func parseRespArgs(resp *response.Response) map[string]string {
	args := make(map[string]string)
	skipArgs := map[string]bool{"capture": true, "code": true, "what": true, "cast": true}
	for _, key := range resp.Args() {
		if !skipArgs[key] {
			args[key], _ = resp.Arg(key)
		}
	}
	return args
}

// maxLineWidth is the target wrap width for long single-line values.
const maxLineWidth = 100

// wrapKeyValue formats "key: value" as one or more lines, word-wrapping value
// at maxLineWidth and indenting continuation lines under the value's column.
func wrapKeyValue(baseIndent, key, value string) []string {
	prefix := baseIndent + key + ": "
	words := strings.Fields(value)
	if len(words) == 0 {
		return []string{strings.TrimRight(prefix, " ")}
	}
	hang := strings.Repeat(" ", len(prefix))
	var lines []string
	cur := prefix
	first := true
	for _, w := range words {
		candidate := cur
		if !first {
			candidate += " "
		}
		candidate += w
		if !first && len(candidate) > maxLineWidth {
			lines = append(lines, cur)
			cur = hang + w
			continue
		}
		cur = candidate
		first = false
	}
	lines = append(lines, cur)
	return lines
}

// parseValue parses a raw response argument value string into display lines or a single value string.
// It returns:
// - isComplex: true if the value is a list, object, or multiline string.
// - singleVal: the scalar value string if !isComplex.
// - lines: indented display lines for list/object/multiline items if isComplex.
// - warning: an optional warning string if quotes or brackets were unmatched.
func parseValue(v string, indent string) (isComplex bool, singleVal string, lines []string, warning string) {
	if strings.Contains(v, "\n") {
		for _, line := range strings.Split(v, "\n") {
			lines = append(lines, indent+line)
		}
		return true, "", lines, ""
	}

	raw := strings.TrimSpace(v)

	// Check for unmatched outer quotes or brackets.
	if strings.HasPrefix(raw, "'") && !strings.HasSuffix(raw, "'") {
		warning = "unmatched '"
	} else if !strings.HasPrefix(raw, "'") && strings.HasSuffix(raw, "'") {
		warning = "unmatched '"
	} else if strings.HasPrefix(raw, "\"") && !strings.HasSuffix(raw, "\"") {
		warning = "unmatched \""
	} else if !strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
		warning = "unmatched \""
	} else if strings.HasPrefix(raw, "[") && !strings.HasSuffix(raw, "]") {
		warning = "unmatched ["
	} else if !strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		warning = "unmatched ]"
	} else if strings.HasPrefix(raw, "{") && !strings.HasSuffix(raw, "}") {
		warning = "unmatched {"
	} else if !strings.HasPrefix(raw, "{") && strings.HasSuffix(raw, "}") {
		warning = "unmatched }"
	}

	// Clean/unwrap surrounding quotes if present.
	clean := raw
	if len(clean) >= 2 && ((strings.HasPrefix(clean, "'") && strings.HasSuffix(clean, "'")) ||
		(strings.HasPrefix(clean, "\"") && strings.HasSuffix(clean, "\""))) {
		clean = clean[1 : len(clean)-1]
	}

	// 1. Try JSON unmarshaling first.
	var jsonVal interface{}
	errClean := json.Unmarshal([]byte(clean), &jsonVal)
	if errClean != nil && clean != raw {
		if json.Unmarshal([]byte(raw), &jsonVal) == nil {
			errClean = nil
		}
	}

	if errClean == nil {
		// If jsonVal is a string, it might be a nested JSON or Spore encoded array/object
		if str, ok := jsonVal.(string); ok {
			strTrim := strings.TrimSpace(str)
			var nestedVal interface{}
			if (strings.HasPrefix(strTrim, "[") && strings.HasSuffix(strTrim, "]")) ||
				(strings.HasPrefix(strTrim, "{") && strings.HasSuffix(strTrim, "}")) {
				if json.Unmarshal([]byte(strTrim), &nestedVal) == nil {
					jsonVal = nestedVal
				}
			}
		}

		switch val := jsonVal.(type) {
		case map[string]interface{}, []interface{}:
			valLines := formatJSONLines(val, indent)
			if len(valLines) == 1 {
				return false, strings.TrimSpace(valLines[0]), nil, warning
			}
			return true, "", valLines, warning
		case string:
			if strings.Contains(val, "\n") {
				var multiline []string
				for _, l := range strings.Split(val, "\n") {
					multiline = append(multiline, indent+l)
				}
				return true, "", multiline, warning
			}
			return false, val, nil, warning
		case bool:
			if val {
				return false, "true", nil, warning
			}
			return false, "false", nil, warning
		case nil:
			return false, "(null)", nil, warning
		default:
			return false, fmt.Sprintf("%v", val), nil, warning
		}
	}

	// 2. Try Spore array syntax [...]
	if strings.HasPrefix(clean, "[") && strings.HasSuffix(clean, "]") {
		inner := strings.TrimSpace(clean[1 : len(clean)-1])
		if inner == "" {
			return true, "", []string{indent + "(empty)"}, warning
		}
		items := splitArgs(inner)
		unwrap := func(item string) string {
			item = strings.TrimSpace(item)
			if len(item) >= 2 && ((strings.HasPrefix(item, "\"") && strings.HasSuffix(item, "\"")) ||
				(strings.HasPrefix(item, "'") && strings.HasSuffix(item, "'"))) {
				item = item[1 : len(item)-1]
			}
			return item
		}
		// A single-item list is displayed as a plain pair rather than a list.
		if len(items) == 1 {
			return false, unwrap(items[0]), nil, warning
		}
		var itemLines []string
		for _, item := range items {
			itemLines = append(itemLines, indent+"- "+unwrap(item))
		}
		return true, "", itemLines, warning
	}

	// 3. Try Spore object syntax {...}
	if strings.HasPrefix(clean, "{") && strings.HasSuffix(clean, "}") {
		inner := strings.TrimSpace(clean[1 : len(clean)-1])
		if inner == "" {
			return true, "", []string{indent + "(empty)"}, warning
		}
		var pairLines []string
		for _, pair := range splitArgs(inner) {
			pair = strings.TrimSpace(pair)
			eachIdx := strings.IndexAny(pair, "=:")
			if eachIdx < 0 {
				pairLines = append(pairLines, indent+pair)
				continue
			}
			key := strings.TrimSpace(pair[:eachIdx])
			val := strings.TrimSpace(pair[eachIdx+1:])
			if len(val) >= 2 && ((strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"")) ||
				(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'"))) {
				val = val[1 : len(val)-1]
			}
			pairLines = append(pairLines, indent+key+": "+val)
		}
		return true, "", pairLines, warning
	}

	// 4. Plain scalar string value
	if strings.Contains(clean, "\n") {
		var multiline []string
		for _, l := range strings.Split(clean, "\n") {
			multiline = append(multiline, indent+l)
		}
		return true, "", multiline, warning
	}

	return false, clean, nil, warning
}

// formatJSONLines recursively formats a JSON value into indented display lines.
func formatJSONLines(v interface{}, indent string) []string {
	switch val := v.(type) {
	case map[string]interface{}:
		if len(val) == 0 {
			return []string{indent + "(empty)"}
		}
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var lines []string
		for _, k := range keys {
			subLines := formatJSONLines(val[k], indent+"  ")
			if len(subLines) == 1 {
				lines = append(lines, indent+k+": "+strings.TrimSpace(subLines[0]))
			} else {
				lines = append(lines, indent+k+":")
				lines = append(lines, subLines...)
			}
		}
		return lines
	case []interface{}:
		if len(val) == 0 {
			return []string{indent + "(empty)"}
		}
		// A single-item list is displayed as a plain pair rather than a list.
		if len(val) == 1 {
			return formatJSONLines(val[0], indent)
		}
		var lines []string
		for _, item := range val {
			subLines := formatJSONLines(item, indent+"  ")
			if len(subLines) == 1 {
				lines = append(lines, indent+"- "+strings.TrimSpace(subLines[0]))
			} else {
				lines = append(lines, indent+"-")
				lines = append(lines, subLines...)
			}
		}
		return lines
	case string:
		return []string{indent + val}
	case bool:
		if val {
			return []string{indent + "true"}
		}
		return []string{indent + "false"}
	case nil:
		return []string{indent + "(null)"}
	default:
		return []string{indent + fmt.Sprintf("%v", val)}
	}
}

// splitArgs splits a comma-separated argument list, respecting nested brackets
// and quoted strings.
func splitArgs(s string) []string {
	var parts []string
	depth := 0
	inDouble := false
	inSingle := false
	escaped := false
	start := 0
	for i, ch := range s {
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inDouble {
			escaped = true
			continue
		}
		switch {
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case (ch == '[' || ch == '{') && !inDouble && !inSingle:
			depth++
		case (ch == ']' || ch == '}') && !inDouble && !inSingle:
			depth--
		case ch == ',' && depth == 0 && !inDouble && !inSingle:
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, strings.TrimSpace(s[start:]))
	}
	return parts
}

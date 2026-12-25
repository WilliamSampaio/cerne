package main

import (
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"io"
	"path/filepath"
	"strconv"
)

func runAgentSessions(args []string, stdout, stderr io.Writer, home string) int {
	limit, cursor, jsonOutput := 0, "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--limit":
			if i+1 >= len(args) {
				return 2
			}
			i++
			value, err := strconv.Atoi(args[i])
			if err != nil {
				return 2
			}
			limit = value
		case "--cursor":
			if i+1 >= len(args) {
				return 2
			}
			i++
			cursor = args[i]
		case "--json":
			jsonOutput = true
		default:
			fmt.Fprintln(stderr, "error: unknown sessions option")
			return 2
		}
	}
	page, err := parsePage(limit, cursor)
	if err != nil {
		fmt.Fprintln(stderr, "error: invalid page")
		return 2
	}
	all, err := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	if err != nil {
		fmt.Fprintln(stderr, "error: sessions unavailable")
		return 1
	}
	items, next := pageSlice(all, page)
	if jsonOutput {
		var nextCursor any
		if next != "" {
			nextCursor = next
		}
		_ = json.NewEncoder(stdout).Encode(map[string]any{"schema_version": 1, "sessions": items, "next_cursor": nextCursor})
		return 0
	}
	for _, item := range items {
		fmt.Fprintln(stdout, item.ID, item.Model, item.FirstMessage)
	}
	if next != "" {
		fmt.Fprintln(stderr, "next cursor:", next)
	}
	return 0
}

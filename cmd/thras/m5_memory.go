package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"thrasymedes/internal/guidance"
	"thrasymedes/internal/projectmemory"
)

const m5MemoryUsage = `Usage: thras memory add|update --id ID --kind fact|decision|pattern --source RELATIVE_PATH --text TEXT
       thras memory inspect [ID]
       thras memory review|forget ID
       thras memory recall QUERY`

func m5Memory(args []string, stdout, stderr io.Writer) int {
	usage := func() int { fmt.Fprintln(stderr, m5MemoryUsage); return 2 }
	if len(args) == 0 {
		return usage()
	}
	verb, operands := args[0], args[1:]
	var record projectmemory.Record
	switch verb {
	case "add", "update":
		fs := flag.NewFlagSet(verb, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&record.ID, "id", "", "record ID")
		fs.StringVar(&record.Kind, "kind", "", "fact, decision, or pattern")
		fs.StringVar(&record.Source, "source", "", "workspace-relative source path")
		fs.StringVar(&record.Text, "text", "", "reviewed assertion")
		if fs.Parse(operands) != nil || fs.NArg() != 0 {
			return usage()
		}
	case "inspect":
		if len(operands) > 1 {
			return usage()
		}
	case "review", "forget":
		if len(operands) != 1 {
			return usage()
		}
	case "recall":
		if len(operands) == 0 {
			return usage()
		}
	case "-h", "--help":
		fmt.Fprintln(stdout, m5MemoryUsage)
		return 0
	default:
		return usage()
	}
	workspace, err := guidance.Workspace("")
	if err != nil {
		fmt.Fprintln(stderr, "memory:", terminalText(err.Error()))
		return 1
	}
	var result any
	switch verb {
	case "add", "update":
		result, err = projectmemory.Set(workspace, record, verb == "update")
	case "review":
		result, err = projectmemory.Review(workspace, operands[0])
	case "forget":
		// Forget removes the durable record; do not print its contents again.
		_, err = projectmemory.Forget(workspace, operands[0])
		result = struct {
			ID    string `json:"id"`
			State string `json:"state"`
		}{operands[0], "forgotten"}
	case "inspect":
		id := ""
		if len(operands) == 1 {
			id = operands[0]
		}
		result, err = projectmemory.Inspect(workspace, id)
	case "recall":
		result, err = projectmemory.Recall(workspace, strings.Join(operands, " "))
	}
	if err != nil {
		fmt.Fprintln(stderr, "memory:", terminalText(err.Error()))
		return 1
	}
	if json.NewEncoder(stdout).Encode(result) != nil {
		fmt.Fprintln(stderr, "could not write memory output")
		return 1
	}
	return 0
}

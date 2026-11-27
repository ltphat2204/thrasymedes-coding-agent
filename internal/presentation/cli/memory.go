package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"thrasymedes/internal/app"
)

const memoryUsage = `Usage: thras memory add|update --id ID --kind fact|decision|pattern --source RELATIVE_PATH --text TEXT
       thras memory inspect [ID]
       thras memory review|forget ID
       thras memory recall QUERY`

func memoryCommand(args []string, stdout, stderr io.Writer, dependencies app.ResourceDependencies) int {
	usage := func() int { fmt.Fprintln(stderr, memoryUsage); return 2 }
	if len(args) == 0 {
		return usage()
	}
	verb, operands := args[0], args[1:]
	var record app.MemoryInput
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
		fmt.Fprintln(stdout, memoryUsage)
		return 0
	default:
		return usage()
	}
	var result any
	var err error
	switch verb {
	case "add", "update":
		result, err = app.SetMemory(dependencies, "", record, verb == "update")
	case "review":
		result, err = app.ReviewMemory(dependencies, "", operands[0])
	case "forget":
		result, err = app.ForgetMemory(dependencies, "", operands[0])
	case "inspect":
		id := ""
		if len(operands) == 1 {
			id = operands[0]
		}
		result, err = app.InspectMemory(dependencies, "", id)
	case "recall":
		result, err = app.RecallMemory(dependencies, "", strings.Join(operands, " "))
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

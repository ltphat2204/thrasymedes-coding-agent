package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func explainContext(args []string, stdout, stderr io.Writer, dependencies core.Dependencies, inspection core.InspectionDependencies) int {
	if len(args) != 2 || args[0] != "--explain" || args[1] == "" {
		fmt.Fprintln(stderr, "Usage: thras context --explain SESSION_ID")
		return 2
	}
	info, err := app.ExplainContext(dependencies, inspection, args[1])
	if err == nil {
		output := json.NewEncoder(stdout)
		output.SetIndent("", "  ")
		err = output.Encode(info)
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	return 0
}

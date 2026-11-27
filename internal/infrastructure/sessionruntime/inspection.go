package sessionruntime

import (
	"errors"
	"path/filepath"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// CanonicalExactWorkspace deliberately does not discover an enclosing Git root.
func CanonicalExactWorkspace(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return "", errors.New("could not determine the workspace directory")
	}
	return path, nil
}

// InspectionDependencies wires only local storage/schema reads. The journal
// owner remains locked while schemas are reconstructed for its recorded checks.
func InspectionDependencies() core.InspectionDependencies {
	return core.InspectionDependencies{
		ReadHandoff:   func(id string) (values.Handoff, error) { h, _, err := session.ReadHandoff(id, nil); return h, err },
		ReadCodeTrace: session.InspectCodeTrace,
		ContextTools: func(path string, j core.Journal) ([]agent.Tool, error) {
			tools, err := broker.Open(path, "")
			if err != nil {
				return nil, err
			}
			defer tools.Close()
			tools.SetSessionLog(j.(*Journal).Log)
			header := j.Metadata()
			if err = tools.SetNPMChecks(header.NPMChecks); err != nil {
				return nil, err
			}
			schemas := tools.Tools()
			if !tools.HasProjectChecks() && header.CheckDigest != "" {
				schemas = append(schemas, tools.CheckDefinition())
			}
			return schemas, nil
		},
	}
}

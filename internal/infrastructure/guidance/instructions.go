package guidance

import (
	"errors"
	"os"
	"path/filepath"

	values "thrasymedes/internal/domain/guidance"
)

const instructionLimit = 8 << 10

// LoadInstructionSources only reads trusted sources. Precedence and conflict
// policy belong to domain/guidance, not to this filesystem loader.
func LoadInstructionSources(workspace string) ([]values.InstructionSource, error) {
	result := []values.InstructionSource{}
	load := func(root *os.Root, scope string) error {
		data, err := readText(root, "AGENTS.md", true, instructionLimit)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		result = append(result, values.InstructionSource{Scope: scope, Source: filepath.Join(root.Name(), "AGENTS.md"), Text: string(data)})
		return nil
	}
	user, err := configRoot(workspace, false)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	if user != nil {
		defer user.Close()
		if err := load(user, "global"); err != nil {
			return result, err
		}
	}
	root, err := openWorkspace(workspace)
	if err != nil {
		return result, err
	}
	defer root.Close()
	if err := load(root, "workspace"); err != nil {
		return result, err
	}
	return result, nil
}

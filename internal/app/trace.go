package app

import core "thrasymedes/internal/usecase/session"

type CodeTrace = core.CodeTrace

func InspectCodeTrace(deps core.InspectionDependencies, id string) (CodeTrace, error) {
	return core.InspectCodeTrace(deps, id)
}

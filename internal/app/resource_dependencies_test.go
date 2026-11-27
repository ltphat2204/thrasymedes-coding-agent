package app_test

import (
	"thrasymedes/internal/infrastructure/resourceadapter"
	"thrasymedes/internal/infrastructure/sessionruntime"
	core "thrasymedes/internal/usecase/session"
)

func sessionDependencies() core.Dependencies {
	deps := sessionruntime.Dependencies()
	resources := resourceadapter.Dependencies()
	deps.Guidance, deps.Memory, deps.CheckTimeout = resources.Sources, resources.Memory, resources.CheckTimeout
	return deps
}

package app

import (
	"thrasymedes/internal/domain/memory"
	"thrasymedes/internal/usecase/resources"
)

type MemoryInput = resources.MemoryInput
type MemoryRecord = memory.Record
type ForgottenMemory = resources.ForgottenMemory

func SetMemory(d ResourceDependencies, start string, input MemoryInput, update bool) (MemoryRecord, error) {
	return resources.SetMemory(d, start, input, update)
}
func ReviewMemory(d ResourceDependencies, start, id string) (MemoryRecord, error) {
	return resources.ReviewMemory(d, start, id)
}
func ForgetMemory(d ResourceDependencies, start, id string) (ForgottenMemory, error) {
	return resources.ForgetMemory(d, start, id)
}
func InspectMemory(d ResourceDependencies, start, id string) ([]MemoryRecord, error) {
	return resources.InspectMemory(d, start, id)
}
func RecallMemory(d ResourceDependencies, start, query string) ([]MemoryRecord, error) {
	return resources.RecallMemory(d, start, query)
}

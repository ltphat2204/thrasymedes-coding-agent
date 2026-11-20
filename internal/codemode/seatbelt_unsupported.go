//go:build !darwin || !cgo

package codemode

import (
	"errors"
	"os/exec"
)

const seatbeltAvailable = false

func detachWorker(*exec.Cmd) {}

func confine() error { return errors.New("Seatbelt support unavailable") }

func verifyDescriptors() error { return confine() }

func proveDenials(launchMessage) error { return confine() }

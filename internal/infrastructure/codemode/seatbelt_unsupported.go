//go:build !darwin || !cgo

package codemode

import (
	"errors"
	"os"
)

const seatbeltAvailable = false

func startWorker(string, *os.File, *os.File) (*os.Process, error) { return nil, confine() }

func confine() error { return errors.New("Seatbelt support unavailable") }

func verifyDescriptors() error { return confine() }

func proveDenials(launchMessage) error { return confine() }

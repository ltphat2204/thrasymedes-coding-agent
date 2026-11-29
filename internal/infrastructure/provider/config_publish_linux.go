package provider

import "golang.org/x/sys/unix"

func publishMissingConfig(dir int, staged string) error {
	return unix.Renameat2(dir, staged, dir, configName, unix.RENAME_NOREPLACE)
}

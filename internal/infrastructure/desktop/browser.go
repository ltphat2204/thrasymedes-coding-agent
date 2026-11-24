package desktop

import (
	"context"
	"os/exec"
	"runtime"
)

func OpenBrowser(ctx context.Context, address string) error {
	launcher := "xdg-open"
	if runtime.GOOS == "darwin" {
		launcher = "open"
	}
	return exec.CommandContext(ctx, launcher, address).Run()
}

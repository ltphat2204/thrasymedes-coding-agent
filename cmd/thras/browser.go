package main

import (
	"context"
	"os/exec"
	"runtime"
)

const chatGPTNotice = "Continue with ChatGPT: Thrasymedes stores your verified account identity and tokens locally to use your ChatGPT plan for inference. Selected prompts, conversation history and broker tool results are sent to OpenAI. Manage usage: https://chatgpt.com/settings/usage"

func openBrowser(ctx context.Context, address string) error {
	launcher := "xdg-open"
	if runtime.GOOS == "darwin" {
		launcher = "open"
	}
	return exec.CommandContext(ctx, launcher, address).Run()
}

package provider

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	defaultCooldown   = time.Second
	maxCooldown       = 5 * time.Minute
	maxInlineWait     = 5 * time.Second
	chatGPTQuotaScope = "chatgpt-plan-app"
)

var errCooldownState = errors.New("could not access private provider cooldown state; check XDG_STATE_HOME")
var errCoolingDown = errors.New("selected provider quota scope is cooling down after a locally observed limit; try again later")

type cooldown struct{ workspace, scope string }

func (c cooldown) check() error {
	if c.scope == "" {
		return nil
	}
	dir, err := c.directory(false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	until, err := c.deadline(dir)
	if err != nil {
		return err
	}
	if time.Now().Before(until) {
		return errCoolingDown
	}
	return nil
}

func (c cooldown) observe(response *http.Response) (time.Duration, error) {
	now := time.Now()
	delay := cooldownDelay(response, now)
	if delay == 0 || c.scope == "" {
		return delay, nil
	}
	dir, err := c.directory(true)
	if err != nil {
		return delay, err
	}
	// Serialize writers so a concurrent short limit cannot erase a longer
	// one. Readers see either complete deadline thanks to atomic replacement.
	fd, err := unix.Open(filepath.Join(dir, c.filename()+".lock"), unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_RDWR, 0600)
	if err != nil {
		return delay, errCooldownState
	}
	defer unix.Close(fd)
	if unix.Flock(fd, unix.LOCK_EX) != nil {
		return delay, errCooldownState
	}
	prior, err := c.deadline(dir)
	if err != nil {
		return delay, err
	}
	until := now.Add(delay)
	if prior.Before(until) && writePrivateProviderFile(dir, c.filename(), []byte(strconv.FormatInt(until.UnixNano(), 10))) != nil {
		return delay, errCooldownState
	}
	return delay, nil
}

func (c cooldown) filename() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("thras/quota/v1\x00"+c.scope)))
}

func (c cooldown) deadline(dir string) (time.Time, error) {
	data, err := readPrivateProviderFile(dir, c.filename())
	if os.IsNotExist(err) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, errCooldownState
	}
	n, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return time.Time{}, errCooldownState
	}
	return time.Unix(0, n), nil
}

func (c cooldown) directory(create bool) (string, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errCooldownState
		}
		state = filepath.Join(home, ".local", "state")
	}
	workspace := c.workspace
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return "", errCooldownState
		}
	}
	if !outsideWorkspace(filepath.Join(state, "thras", "provider-limits"), workspace) {
		return "", errCooldownState
	}
	if create && os.MkdirAll(state, 0700) != nil {
		return "", errCooldownState
	}
	for _, part := range []string{"thras", "provider-limits"} {
		state = filepath.Join(state, part)
		if create {
			if err := os.Mkdir(state, 0700); err != nil && !os.IsExist(err) {
				return "", errCooldownState
			}
		}
		info, err := os.Lstat(state)
		if os.IsNotExist(err) {
			return "", err
		}
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || !trustedConfigOwner(info) {
			return "", errCooldownState
		}
	}
	return state, nil
}

func cooldownDelay(response *http.Response, now time.Time) time.Duration {
	if response == nil {
		return defaultCooldown
	}
	value := strings.TrimSpace(response.Header.Get("Retry-After"))
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		return time.Duration(min(seconds, uint64(maxCooldown/time.Second))) * time.Second
	} else if errors.Is(err, strconv.ErrRange) {
		return maxCooldown
	}
	if until, err := http.ParseTime(value); err == nil {
		return max(0, min(until.Sub(now), maxCooldown))
	}
	return defaultCooldown
}

func waitCooldown(ctx context.Context, delay time.Duration) error {
	if delay == 0 {
		return ctx.Err()
	}
	wait := time.NewTimer(min(delay, maxInlineWait))
	defer wait.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-wait.C:
		return nil
	}
}

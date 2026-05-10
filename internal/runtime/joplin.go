package runtime

import (
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// FindJoplinPID returns a best-effort PID for a running Joplin process.
func FindJoplinPID(ctx context.Context) (int, bool) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "tasklist", "/FI", "IMAGENAME eq Joplin.exe", "/FO", "CSV", "/NH")
	} else {
		cmd = exec.CommandContext(ctx, "pgrep", "-f", "Joplin|joplin")
	}
	out, err := cmd.Output()
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(strings.TrimSpace(string(out)))
	if len(fields) == 0 {
		return 0, false
	}
	if runtime.GOOS == "windows" {
		line := strings.Trim(fields[0], `"`)
		parts := strings.Split(line, `","`)
		if len(parts) < 2 {
			return 0, false
		}
		pid, err := strconv.Atoi(strings.Trim(parts[1], `"`))
		return pid, err == nil
	}
	pid, err := strconv.Atoi(fields[0])
	return pid, err == nil
}

// LaunchJoplin starts Joplin without waiting for it to exit.
func LaunchJoplin(ctx context.Context, appPath string) error {
	if strings.TrimSpace(appPath) == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, appPath)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-ctx.Done():
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}()
	return nil
}

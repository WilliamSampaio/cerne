package tools

import (
	"context"
	"errors"
	"github.com/WilliamSampaio/cerne-cli/internal/proctree"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func RunShell(ctx context.Context, cwd, command string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	if timeout > 10*time.Minute {
		timeout = 10 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(runCtx, "/bin/sh", "-c", command)
	}
	cmd.Dir = cwd
	cmd.Stdin = strings.NewReader("")
	// A background child keeps the output pipe open; stop waiting for it once the command itself exits.
	cmd.WaitDelay = time.Second
	cmd.Env = safeEnvironment()
	var output limitedOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := proctree.Run(cmd)
	if runCtx.Err() != nil {
		return output.String(), runCtx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // The command succeeded; only a background child still held the output.
	}
	return output.String(), err
}
func safeEnvironment() []string {
	out := make([]string, 0)
	for _, value := range os.Environ() {
		upper := strings.ToUpper(strings.SplitN(value, "=", 2)[0])
		if strings.Contains(upper, "TOKEN") || strings.Contains(upper, "SECRET") || strings.Contains(upper, "PASSWORD") || strings.Contains(upper, "API_KEY") {
			continue
		}
		out = append(out, value)
	}
	return out
}

type limitedOutput struct {
	data  []byte
	total int
}

func (o *limitedOutput) Write(data []byte) (int, error) {
	const max = 32 << 10
	const marker = "\n[output truncated]\n"
	n := len(data)
	o.total += n
	if o.total <= max {
		o.data = append(o.data, data...)
		return n, nil
	}
	const head = (max - len(marker)) / 2
	const tail = max - len(marker) - head
	combined := append(o.data, data...)
	o.data = append(append([]byte(nil), combined[:head]...), combined[len(combined)-tail:]...)
	return n, nil
}
func (o *limitedOutput) String() string {
	if o.total <= 32<<10 {
		return string(o.data)
	}
	const marker = "\n[output truncated]\n"
	const head = ((32 << 10) - len(marker)) / 2
	return string(o.data[:head]) + marker + string(o.data[head:])
}

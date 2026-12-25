package tools

import (
	"context"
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
	cmd.Env = safeEnvironment()
	var output limitedOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := proctree.Run(cmd)
	if runCtx.Err() != nil {
		return output.String(), runCtx.Err()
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

type limitedOutput struct{ data []byte }

func (o *limitedOutput) Write(data []byte) (int, error) {
	const max = 32 << 10
	if len(o.data) < max {
		n := max - len(o.data)
		if n > len(data) {
			n = len(data)
		}
		o.data = append(o.data, data[:n]...)
	}
	return len(data), nil
}
func (o *limitedOutput) String() string { return string(o.data) }

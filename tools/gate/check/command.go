package check

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const DeadlineEnv = "SCOUT_GATE_DEADLINE"

// Command cancels the process group so compilers and test binaries cannot keep
// the gate's output pipes open after a deadline. It also passes the deadline to
// tests that launch their own gate commands.
func Command(ctx context.Context, dir string, env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	if deadline, ok := ctx.Deadline(); ok {
		cmd.Env = append(cmd.Environ(), DeadlineEnv+"="+deadline.UTC().Format(time.RFC3339Nano))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		} else {
			return err
		}
	}
	cmd.WaitDelay = time.Second
	return cmd
}

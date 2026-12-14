package hidden

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW, which syscall doesn't name.
const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

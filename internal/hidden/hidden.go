// Package hidden starts programs that helios reads the output of, such as
// git, without a console window. On Windows a console program started by a
// process that has no console of its own, such as a hook an editor runs, the
// dashboard the desktop app runs, or a background sync, gets a new console
// window, which flashes on screen for each git call.
package hidden

import "os/exec"

// Command is exec.Command for a program whose output helios reads and that
// must not open a window.
func Command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	hide(cmd)
	return cmd
}

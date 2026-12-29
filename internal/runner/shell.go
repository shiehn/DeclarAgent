package runner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ShellResult holds the output of a shell command.
type ShellResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Run executes a command via a shell (sh -c on POSIX; sh.exe from PATH or
// Git for Windows on Windows, falling back to cmd /C) and captures output.
func Run(command, workDir string) *ShellResult {
	cmd := buildShellCommand(command)
	if workDir != "" {
		cmd.Dir = workDir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	return &ShellResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	}
}

func buildShellCommand(command string) *exec.Cmd {
	if runtime.GOOS != "windows" {
		return exec.Command("sh", "-c", command)
	}

	if shPath, err := exec.LookPath("sh"); err == nil {
		return exec.Command(shPath, "-c", command)
	}

	candidates := []string{}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates,
			filepath.Join(pf, "Git", "usr", "bin", "sh.exe"),
			filepath.Join(pf, "Git", "bin", "sh.exe"),
		)
	}
	if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
		candidates = append(candidates,
			filepath.Join(pf86, "Git", "usr", "bin", "sh.exe"),
		)
	}
	candidates = append(candidates, `C:\Program Files\Git\usr\bin\sh.exe`)

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			cmd := exec.Command(candidate, "-c", command)
			extraDirs := []string{filepath.Dir(candidate)}
			// If Git\bin\sh.exe was matched, also include sibling Git\usr\bin
			// so POSIX utilities (grep, wc, printf, cut) are on PATH.
			if strings.EqualFold(filepath.Base(filepath.Dir(candidate)), "bin") &&
				strings.EqualFold(filepath.Base(filepath.Dir(filepath.Dir(candidate))), "Git") {
				usrBin := filepath.Join(filepath.Dir(filepath.Dir(candidate)), "usr", "bin")
				if uInfo, err := os.Stat(usrBin); err == nil && uInfo.IsDir() {
					extraDirs = append(extraDirs, usrBin)
				}
			}
			cmd.Env = prependPath(os.Environ(), extraDirs)
			return cmd
		}
	}

	return exec.Command("cmd", "/C", command)
}

func prependPath(env []string, dirs []string) []string {
	prefix := strings.Join(dirs, string(os.PathListSeparator))
	updated := make([]string, 0, len(env)+1)
	found := false
	for _, entry := range env {
		idx := strings.IndexByte(entry, '=')
		if idx > 0 && strings.EqualFold(entry[:idx], "PATH") {
			val := entry[idx+1:]
			if val != "" {
				updated = append(updated, entry[:idx+1]+prefix+string(os.PathListSeparator)+val)
			} else {
				updated = append(updated, entry[:idx+1]+prefix)
			}
			found = true
			continue
		}
		updated = append(updated, entry)
	}
	if !found {
		updated = append(updated, "PATH="+prefix)
	}
	return updated
}

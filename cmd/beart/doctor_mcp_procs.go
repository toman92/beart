package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type mcpProcessInfo struct {
	PID       int
	PPID      int
	Cmd       string
	ParentCmd string
}

// listBeartMCPProcesses returns running beart-mcp processes on Linux (/proc).
func listBeartMCPProcesses() ([]mcpProcessInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	var out []mcpProcessInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil || len(cmdline) == 0 {
			continue
		}
		cmd := strings.ReplaceAll(string(cmdline), "\x00", " ")
		cmd = strings.TrimSpace(cmd)
		base := filepath.Base(strings.Fields(cmd)[0])
		if base != "beart-mcp" {
			continue
		}

		ppid := readPPID(pid)
		out = append(out, mcpProcessInfo{
			PID:       pid,
			PPID:      ppid,
			Cmd:       cmd,
			ParentCmd: readProcessCmdline(ppid),
		})
	}
	return out, nil
}

func readPPID(pid int) int {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0
	}
	fields := splitProcStatFields(string(data))
	if len(fields) < 4 {
		return 0
	}
	ppid, _ := strconv.Atoi(fields[3])
	return ppid
}

// splitProcStatFields splits /proc/pid/stat; comm may contain spaces inside ( ).
func splitProcStatFields(stat string) []string {
	end := -1
	for i := len(stat) - 1; i >= 0; i-- {
		if stat[i] == ')' {
			end = i
			break
		}
	}
	if end < 0 {
		return nil
	}
	start := -1
	for i := 0; i < end; i++ {
		if stat[i] == '(' {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	prefix := stat[:start]
	suffix := stat[end+2:]
	out := append(trimSpaceFields(prefix), stat[start:end+1])
	out = append(out, trimSpaceFields(suffix)...)
	return out
}

func trimSpaceFields(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

func readProcessCmdline(pid int) string {
	if pid <= 1 {
		if pid == 1 {
			return "init"
		}
		return "unknown"
	}
	cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || len(cmdline) == 0 {
		return "unknown"
	}
	cmd := strings.ReplaceAll(string(cmdline), "\x00", " ")
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "unknown"
	}
	// Shorten long parent commands for display.
	if len(cmd) > 80 {
		return cmd[:77] + "..."
	}
	return cmd
}

func doctorMCPProcessCheck() doctorCheck {
	procs, err := listBeartMCPProcesses()
	if err != nil {
		return doctorCheck{
			Name:    "beart-mcp processes",
			OK:      true,
			Warning: true,
			Detail:  "could not enumerate processes: " + err.Error(),
		}
	}

	switch len(procs) {
	case 0:
		return doctorCheck{
			Name:   "beart-mcp processes",
			OK:     true,
			Detail: "none running (normal when no MCP host is connected)",
		}
	case 1:
		p := procs[0]
		return doctorCheck{
			Name:   "beart-mcp processes",
			OK:     true,
			Detail: fmt.Sprintf("1 process (pid %d, host: %s)", p.PID, p.ParentCmd),
		}
	default:
		var b strings.Builder
		fmt.Fprintf(&b, "%d processes (one per MCP host is normal): ", len(procs))
		for i, p := range procs {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(&b, "pid %d host=%s", p.PID, p.ParentCmd)
			if p.PPID == 1 {
				b.WriteString(" [orphan? parent=init]")
			}
		}
		b.WriteString(". Toggle MCP in unused hosts, or run `beart upgrade --restart-mcp` / `./deploy/upgrade.sh --restart-mcp`.")
		return doctorCheck{
			Name:    "beart-mcp processes",
			OK:      true,
			Warning: true,
			Detail:  b.String(),
		}
	}
}

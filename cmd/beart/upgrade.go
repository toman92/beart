package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var upgradeBinaries = []string{"beart", "beartd", "beart-mcp"}

func handleUpgrade(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	binDir := fs.String("bin-dir", "", "directory containing built binaries (required)")
	bindir := fs.String("bindir", defaultBindir(), "install destination (~/.local/bin)")
	includeTUI := fs.Bool("tui", false, "also install beart-tui from bin-dir")
	restartMCP := fs.Bool("restart-mcp", false, "stop running beart-mcp processes so hosts reload the new binary")
	skipDaemon := fs.Bool("no-daemon", false, "do not stop/start systemd beart-daemon")
	dryRun := fs.Bool("dry-run", false, "print actions without installing")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	if *binDir == "" {
		fmt.Fprintln(os.Stderr, "usage: beart upgrade --bin-dir <path> [--bindir ~/.local/bin] [--tui] [--restart-mcp]")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "From a git checkout, run:  ./deploy/upgrade.sh")
		fmt.Fprintln(os.Stderr, "Or build first, then:     beart upgrade --bin-dir ./bin [--tui] [--restart-mcp]")
		os.Exit(2)
	}

	srcDir, err := filepath.Abs(*binDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: bin-dir: %v\n", err)
		os.Exit(1)
	}
	destDir, err := filepath.Abs(*bindir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: bindir: %v\n", err)
		os.Exit(1)
	}

	for _, name := range upgradeBinaries {
		if _, err := os.Stat(filepath.Join(srcDir, name)); err != nil {
			fmt.Fprintf(os.Stderr, "error: missing %s in %s (build first)\n", name, srcDir)
			os.Exit(1)
		}
	}
	if *includeTUI {
		if _, err := os.Stat(filepath.Join(srcDir, "beart-tui")); err != nil {
			fmt.Fprintf(os.Stderr, "error: --tui set but beart-tui not found in %s\n", srcDir)
			os.Exit(1)
		}
	}

	if *dryRun {
		printUpgradePlan(jsonOut, srcDir, destDir, *includeTUI, *restartMCP, *skipDaemon)
		return
	}

	if !*skipDaemon {
		stopBeartDaemon()
	}

	installed := make([]string, 0, len(upgradeBinaries)+1)
	for _, name := range upgradeBinaries {
		src := filepath.Join(srcDir, name)
		dest := filepath.Join(destDir, name)
		if err := installBinary(src, dest); err != nil {
			fmt.Fprintf(os.Stderr, "error installing %s: %v\n", name, err)
			os.Exit(1)
		}
		installed = append(installed, dest)
	}
	if *includeTUI {
		dest := filepath.Join(destDir, "beart-tui")
		if err := installBinary(filepath.Join(srcDir, "beart-tui"), dest); err != nil {
			fmt.Fprintf(os.Stderr, "error installing beart-tui: %v\n", err)
			os.Exit(1)
		}
		installed = append(installed, dest)
	}

	if *restartMCP {
		restartBeartMCP()
	}

	if !*skipDaemon {
		startBeartDaemon()
	}

	staleMCP, _ := listBeartMCPProcesses()

	if jsonOut {
		printJSON(map[string]any{
			"ok":              true,
			"installed":       installed,
			"restart_mcp":     *restartMCP,
			"stale_mcp_count": len(staleMCP),
		})
		return
	}

	fmt.Println("Upgrade complete.")
	for _, p := range installed {
		fmt.Printf("  %s\n", p)
	}
	if len(staleMCP) > 0 && !*restartMCP {
		fmt.Println()
		fmt.Printf("%d beart-mcp process(es) still running the previous build.\n", len(staleMCP))
		fmt.Println("Restart MCP in your IDE(s), or re-run with --restart-mcp.")
	} else if *restartMCP {
		fmt.Println("beart-mcp processes restarted — reconnect MCP in your IDE if needed.")
	}
	fmt.Println("Run `beart doctor` to verify.")
}

func printUpgradePlan(jsonOut bool, srcDir, destDir string, tui, restartMCP, skipDaemon bool) {
	plan := map[string]any{
		"dry_run":        true,
		"from":           srcDir,
		"to":             destDir,
		"binaries":       upgradeBinaries,
		"tui":            tui,
		"restart_mcp":    restartMCP,
		"restart_daemon": !skipDaemon,
	}
	if jsonOut {
		printJSON(plan)
		return
	}
	fmt.Printf("Would upgrade %s -> %s\n", srcDir, destDir)
	for _, name := range upgradeBinaries {
		fmt.Printf("  %s\n", name)
	}
	if tui {
		fmt.Println("  beart-tui")
	}
	if !skipDaemon {
		fmt.Println("  stop/start beart-daemon")
	}
	if restartMCP {
		fmt.Println("  restart beart-mcp processes")
	}
}

func defaultBindir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "~/.local/bin"
	}
	return filepath.Join(home, ".local", "bin")
}

func stopBeartDaemon() {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return
	}
	_ = exec.Command("systemctl", "--user", "stop", "beart-daemon.service").Run()
}

func startBeartDaemon() {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	_ = exec.Command("systemctl", "--user", "start", "beart-daemon.service").Run()
}

func restartBeartMCP() {
	procs, _ := listBeartMCPProcesses()
	if len(procs) == 0 {
		return
	}
	for _, p := range procs {
		proc, err := os.FindProcess(p.PID)
		if err != nil {
			continue
		}
		_ = proc.Signal(os.Interrupt)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		remaining, _ := listBeartMCPProcesses()
		if len(remaining) == 0 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, p := range procs {
		proc, err := os.FindProcess(p.PID)
		if err != nil {
			continue
		}
		_ = proc.Kill()
	}
}

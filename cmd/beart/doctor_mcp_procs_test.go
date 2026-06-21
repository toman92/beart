package main

import (
	"strconv"
	"testing"
)

func TestReadPPIDFromStatLine(t *testing.T) {
	stat := "95179 (beart-mcp) S 78193 78193 0 -1 4194304"
	fields := splitProcStatFields(stat)
	if len(fields) < 4 {
		t.Fatalf("fields = %v", fields)
	}
	ppid, err := strconv.Atoi(fields[3])
	if err != nil || ppid != 78193 {
		t.Fatalf("ppid = %d, want 78193", ppid)
	}
}

func TestSplitProcStatFields_CommWithSpaces(t *testing.T) {
	stat := "42 (be art mcp) R 7 7 7 0 -1"
	fields := splitProcStatFields(stat)
	if len(fields) < 4 || fields[1] != "(be art mcp)" || fields[3] != "7" {
		t.Fatalf("fields = %v", fields)
	}
}

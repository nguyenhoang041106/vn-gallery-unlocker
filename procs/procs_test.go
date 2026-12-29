package procs

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSeesAProgramRunningInAFolder(t *testing.T) {
	if os.Getenv("WAIT") != "" {
		if open, _ := In(filepath.Dir(os.Args[0])); len(open) != 0 {
			os.Exit(3) // it saw itself
		}
		os.Stdout.WriteString("ready")
		io.ReadAll(os.Stdin)
		os.Exit(0)
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip()
	}
	dir := t.TempDir()
	me, _ := os.Executable()
	data, _ := os.ReadFile(me)
	exe := filepath.Join(dir, "Game.exe")
	os.WriteFile(exe, data, 0o755)
	if open, err := In(dir); err != nil || len(open) != 0 {
		t.Fatalf("before: %v %v", open, err)
	}
	cmd := exec.Command(exe, "-test.run", "TestSeesAProgramRunningInAFolder")
	cmd.Env = append(os.Environ(), "WAIT=1")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	io.ReadFull(out, make([]byte, 5))
	open, err := In(dir)
	in.Close()
	if end := cmd.Wait(); end != nil {
		t.Error("the program sees itself: ", end)
	}
	if err != nil || len(open) != 1 || open[0] != "Game.exe" {
		t.Errorf("while open: %v %v", open, err)
	}
}

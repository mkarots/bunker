package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunExitsCleanlyOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer

	done := make(chan error, 1)
	go func() {
		done <- run(ctx, &out)
	}()

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("run() returned unexpected error: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "bunkerd: ready") {
		t.Errorf("expected startup message in output, got %q", got)
	}
	if !strings.Contains(got, "bunkerd: shutting down") {
		t.Errorf("expected shutdown message in output, got %q", got)
	}
}

func TestMainExitsCleanlyOnSignal(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bunkerd")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	signals := []struct {
		name string
		sig  os.Signal
	}{
		{name: "SIGINT", sig: os.Interrupt},
		{name: "SIGTERM", sig: syscall.SIGTERM},
	}

	for _, tc := range signals {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(bin)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatalf("StdoutPipe() failed: %v", err)
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr

			if err := cmd.Start(); err != nil {
				t.Fatalf("Start() failed: %v", err)
			}
			t.Cleanup(func() {
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
			})

			lines := make(chan string, 4)
			scanDone := make(chan error, 1)
			go func() {
				sc := bufio.NewScanner(stdout)
				for sc.Scan() {
					lines <- sc.Text()
				}
				close(lines)
				scanDone <- sc.Err()
			}()

			// Waiting for the ready line guarantees signal.NotifyContext is installed
			// before we send the signal.
			select {
			case line, ok := <-lines:
				if !ok || !strings.Contains(line, "bunkerd: ready") {
					t.Fatalf("expected startup line, got %q (ok=%v)", line, ok)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for bunkerd startup line")
			}

			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatalf("Signal(%s) failed: %v", tc.name, err)
			}

			select {
			case line, ok := <-lines:
				if !ok || !strings.Contains(line, "bunkerd: shutting down") {
					t.Fatalf("expected shutdown line, got %q (ok=%v)", line, ok)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("timed out waiting for bunkerd shutdown line after %s", tc.name)
			}

			waitDone := make(chan error, 1)
			go func() {
				waitDone <- cmd.Wait()
			}()

			select {
			case err := <-waitDone:
				if err != nil {
					t.Fatalf("bunkerd exited with error after %s: %v (stderr=%q)", tc.name, err, stderr.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("timed out waiting for bunkerd to exit after %s", tc.name)
			}

			if err := <-scanDone; err != nil {
				t.Fatalf("stdout scanner error: %v", err)
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
		})
	}
}

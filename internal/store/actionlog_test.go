package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingFile struct{ failure string }

func (f failingFile) Write(b []byte) (int, error) {
	switch f.failure {
	case "short":
		return 1, nil
	case "write":
		return 1, io.ErrClosedPipe
	}
	return len(b), nil
}

func (f failingFile) Sync() error {
	if f.failure == "sync" {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (f failingFile) Close() error {
	if f.failure == "close" {
		return io.ErrClosedPipe
	}
	return nil
}

func TestAppendRollsBackOnFailure(t *testing.T) {
	for _, failure := range []string{"short", "write", "close", "sync"} {
		t.Run(failure, func(t *testing.T) {
			rolledBack := false
			err := appendLine(failingFile{failure}, []byte("{}\n"), func() error { rolledBack = true; return io.ErrNoProgress })
			if !rolledBack || !errors.Is(err, io.ErrNoProgress) {
				t.Fatal("lost rollback error", err)
			}
		})
	}
}

func TestCorruptLogFailsClosed(t *testing.T) {
	for _, tail := range []string{"{", "{}", "invalid\n"} {
		path := filepath.Join(t.TempDir(), "log")
		input := "{}\n" + tail
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		err := Log(path).Replay(func(Action) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != input {
			t.Fatal("damaged log modified")
		}
	}
}

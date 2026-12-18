package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// A single service owns this file. Callers serialize append, replay and reset.
type Log string

func (l Log) Reset() error { return os.WriteFile(string(l), nil, 0600) }

func (l Log) Append(a Action) error {
	line, err := json.Marshal(a)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(string(l), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	return appendLine(f, append(line, '\n'), func() error { return os.Truncate(string(l), info.Size()) })
}

type logFile interface {
	io.WriteCloser
	Sync() error
}

func appendLine(f logFile, line []byte, rollback func() error) error {
	n, err := f.Write(line)
	if err == nil && n != len(line) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return errors.Join(err, rollback())
	}
	return nil
}

// Never silently discard a damaged tail. Include the line number without logging family text.
func (l Log) Replay(apply func(Action) error) error {
	f, err := os.Open(string(l))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for line := 1; ; line++ {
		raw, err := reader.ReadBytes('\n')
		if err == io.EOF {
			if len(raw) == 0 {
				return nil
			}
			return fmt.Errorf("action log line %d: missing final newline, check for an interrupted write", line)
		}
		if err != nil {
			return fmt.Errorf("action log line %d: %w", line, err)
		}
		var a Action
		if json.Unmarshal(raw, &a) != nil {
			return fmt.Errorf("action log line %d: malformed record", line)
		}
		if err := apply(a); err != nil {
			return fmt.Errorf("action log line %d: %w", line, err)
		}
	}
}

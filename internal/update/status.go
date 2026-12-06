// Package update persists the state of a panel self-update so the UI can show
// progress even after the panel process has restarted.
package update

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	StatePending = "pending"
	StateSuccess = "success"
	StateFailed  = "failed"
)

// Status is written by the panel before the restart and finalized by the
// rollback-check process after the new panel has passed its health check.
type Status struct {
	RunID      string `json:"runId"`
	State      string `json:"state"`
	Message    string `json:"message,omitempty"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt,omitempty"`
}

// FilePath returns the status file path inside the panel data directory.
// It deliberately lives outside the binary and database so it survives a
// binary replacement and can be read by the restarted panel.
func FilePath(dataDir string) string {
	return filepath.Join(dataDir, "update-status.json")
}

// NewRunID returns a decimal timestamp. The UI treats it as an opaque string,
// so we never expose it as a JavaScript number (UnixNano exceeds 2^53).
func NewRunID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 10)
}

func Read(path string) (Status, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(data, &st); err != nil {
		return Status{}, err
	}
	return st, nil
}

func Write(path string, st Status) error {
	if path == "" {
		return fmt.Errorf("update status path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

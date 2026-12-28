package reliability

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxCheckpointBytes = 2 << 20

// LoadCheckpoint strictly decodes a bounded local checkpoint file.
func LoadCheckpoint(path string) (Checkpoint, error) {
	if path == "" {
		return Checkpoint{}, errors.New("checkpoint path is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return Checkpoint{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Checkpoint{}, err
	}
	if info.Size() > maxCheckpointBytes {
		return Checkpoint{}, fmt.Errorf("checkpoint exceeds %d bytes", maxCheckpointBytes)
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxCheckpointBytes+1))
	decoder.DisallowUnknownFields()
	var checkpoint Checkpoint
	if err := decoder.Decode(&checkpoint); err != nil {
		return Checkpoint{}, fmt.Errorf("decode checkpoint: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Checkpoint{}, errors.New("checkpoint contains multiple JSON values")
		}
		return Checkpoint{}, fmt.Errorf("checkpoint trailing data: %w", err)
	}
	if err := checkpoint.Validate(); err != nil {
		return Checkpoint{}, err
	}
	return checkpoint, nil
}

// SaveCheckpoint atomically replaces a local recovery cursor with mode 0600.
// It is not transactionally coupled to PostgreSQL; a crash between a database
// commit and checkpoint replacement can still cause at-least-once replay.
func SaveCheckpoint(path string, checkpoint Checkpoint) error {
	if path == "" {
		return errors.New("checkpoint path is required")
	}
	if err := checkpoint.Validate(); err != nil {
		return err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create checkpoint directory: %w", err)
	}
	encoded, err := json.MarshalIndent(checkpoint, "", "  ")
	if err != nil {
		return fmt.Errorf("encode checkpoint: %w", err)
	}
	encoded = append(encoded, '\n')
	temporary, err := os.CreateTemp(directory, ".stream-checkpoint-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary checkpoint: %w", err)
	}
	temporaryName := temporary.Name()
	cleanup := func() { _ = os.Remove(temporaryName) }
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		cleanup()
		return fmt.Errorf("secure temporary checkpoint: %w", err)
	}
	if _, err := io.Copy(temporary, bytes.NewReader(encoded)); err != nil {
		_ = temporary.Close()
		cleanup()
		return fmt.Errorf("write checkpoint: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		cleanup()
		return fmt.Errorf("sync checkpoint: %w", err)
	}
	if err := temporary.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close checkpoint: %w", err)
	}
	if err := os.Rename(temporaryName, path); err != nil {
		cleanup()
		return fmt.Errorf("replace checkpoint: %w", err)
	}
	if dir, err := os.Open(directory); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

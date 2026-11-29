package settings

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type stubTempFile struct {
	name     string
	writeErr error
	closeErr error
	closes   int
}

func (f *stubTempFile) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}

func (f *stubTempFile) Name() string { return f.name }

func (f *stubTempFile) Close() error {
	f.closes++
	return f.closeErr
}

func stubStore(t *testing.T, file *stubTempFile) *Store {
	t.Helper()
	return &Store{
		path:       filepath.Join(t.TempDir(), "settings.json"),
		createTemp: func(string, string) (tempFile, error) { return file, nil },
		marshal:    marshalSettings,
	}
}

func TestSaveReportsWriteFailure(t *testing.T) {
	file := &stubTempFile{
		name:     filepath.Join(t.TempDir(), "settings.tmp"),
		writeErr: errors.New("disk full"),
	}
	err := stubStore(t, file).Save(Default())
	if err == nil || !strings.Contains(err.Error(), "write settings") {
		t.Fatalf("Save error = %v, want a write failure", err)
	}
	if file.closes != 1 {
		t.Fatalf("Close called %d times, want 1", file.closes)
	}
}

func TestSaveReportsWriteAndCloseFailure(t *testing.T) {
	file := &stubTempFile{
		name:     filepath.Join(t.TempDir(), "settings.tmp"),
		writeErr: errors.New("disk full"),
		closeErr: errors.New("close failed"),
	}
	err := stubStore(t, file).Save(Default())
	if err == nil || !strings.Contains(err.Error(), "(close: close failed)") {
		t.Fatalf("Save error = %v, want the close failure", err)
	}
	if file.closes != 1 {
		t.Fatalf("Close called %d times, want 1", file.closes)
	}
}

func TestSaveReportsCloseFailure(t *testing.T) {
	file := &stubTempFile{
		name:     filepath.Join(t.TempDir(), "settings.tmp"),
		closeErr: errors.New("close failed"),
	}
	err := stubStore(t, file).Save(Default())
	if err == nil || !strings.Contains(err.Error(), "write settings: close failed") {
		t.Fatalf("Save error = %v, want the close failure", err)
	}
}

func TestSaveReportsMarshalFailure(t *testing.T) {
	store := &Store{
		path:    filepath.Join(t.TempDir(), "settings.json"),
		marshal: func(Settings) ([]byte, error) { return nil, errors.New("marshal failed") },
	}
	err := store.Save(Default())
	if err == nil || !strings.Contains(err.Error(), "marshal failed") {
		t.Fatalf("Save error = %v, want the marshal failure", err)
	}
}

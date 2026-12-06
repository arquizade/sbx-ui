package sbx

import (
	"errors"
	"testing"
)

func TestStreamWriterErrorBranches(t *testing.T) {
	sentinel := errors.New("emit failed")

	w := &streamWriter{
		stream: "stdout",
		emit: func(StreamEvent) error {
			return sentinel
		},
	}
	if _, err := w.Write([]byte("a\n")); !errors.Is(err, sentinel) {
		t.Fatalf("Write error = %v, want sentinel", err)
	}
	if _, err := w.Write([]byte("b")); !errors.Is(err, sentinel) {
		t.Fatalf("second Write error = %v, want the sticky sentinel", err)
	}
	if err := w.Flush(); !errors.Is(err, sentinel) {
		t.Fatalf("Flush error = %v, want the sticky sentinel", err)
	}

	empty := &streamWriter{emit: func(StreamEvent) error { return nil }}
	if err := empty.Flush(); err != nil {
		t.Fatalf("empty Flush = %v, want nil", err)
	}

	partial := &streamWriter{
		stream:  "stderr",
		pending: []byte("tail"),
		emit: func(StreamEvent) error {
			return sentinel
		},
	}
	if err := partial.Flush(); !errors.Is(err, sentinel) {
		t.Fatalf("partial Flush error = %v, want sentinel", err)
	}
}

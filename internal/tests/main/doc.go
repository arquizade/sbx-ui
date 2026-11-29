// Package maintest exercises the compiled sbx-ui binary: startup, the embedded
// frontend, the settings directory and graceful shutdown on SIGTERM. main() is
// the only way to cover the process-level behaviour, so these tests build the
// binary and run it as a child process.
package maintest

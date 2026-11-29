//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package main

import (
	"errors"
	"os/exec"
)

var errDetachedUnsupported = errors.New("detached mode is not supported on this platform")

func detachProcess(*exec.Cmd) error { return errDetachedUnsupported }
func terminateProcess(int) error    { return errDetachedUnsupported }
func killProcess(int) error         { return errDetachedUnsupported }
func processAlive(int) bool         { return false }

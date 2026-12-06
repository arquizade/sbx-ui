//go:build !darwin

package terminal

import "context"

func open(context.Context, string) error {
	return ErrUnsupported
}

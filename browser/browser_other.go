//go:build !darwin && !linux && !windows

package browser

import "context"

func open(context.Context, string) ([]byte, error) {
	return nil, ErrUnsupported
}

//go:build !linux

package nodeupdate

import "errors"

func room(string) (uint64, error) { return 0, errors.New("only Linux has packages") }

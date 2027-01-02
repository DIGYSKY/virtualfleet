//go:build !linux

package nodeguard

import "errors"

func links() ([]Link, error) { return nil, errors.New("the exposure of a node is only known on linux") }

func bounds() map[string]bound { return nil }

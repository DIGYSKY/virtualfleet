// Package units reads and writes sizes the way people do (C-01). As in Docker
// and libvirt, 1K is 1024 bytes.
package units

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const prefixes = "KMGT"

// ParseSize reads "512M", "4G", "1.5GiB" or a number of bytes.
func ParseSize(s string) (int64, error) {
	invalid := fmt.Errorf("invalid size %q: use a number and a unit, such as 512M or 4G", s)
	text := strings.ToUpper(strings.TrimSpace(s))
	text = strings.TrimSuffix(strings.TrimSuffix(text, "IB"), "B")
	factor := 1.0
	if n := len(text); n > 0 {
		if i := strings.IndexByte(prefixes, text[n-1]); i >= 0 {
			factor = math.Pow(1024, float64(i+1))
			text = text[:n-1]
		}
	}
	if text == "" || strings.Trim(text, "0123456789.") != "" {
		return 0, invalid
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value*factor >= math.MaxInt64 {
		return 0, invalid
	}
	return int64(value * factor), nil
}

// FormatCPU writes a number of virtual CPUs, such as 1.5.
func FormatCPU(n float64) string {
	return strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64)
}

// FormatSize writes a size with at most one decimal, such as 1.5G.
func FormatSize(n int64) string {
	value, unit := float64(n), ""
	for i := 0; i < len(prefixes) && value >= 1024; i++ {
		value, unit = value/1024, prefixes[i:i+1]
	}
	if unit == "" {
		return fmt.Sprintf("%dB", n)
	}
	return strings.TrimSuffix(strconv.FormatFloat(value, 'f', 1, 64), ".0") + unit
}

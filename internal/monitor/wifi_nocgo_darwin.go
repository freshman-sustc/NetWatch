//go:build darwin && !cgo

package monitor

func macSignal(string) int { return Skipped }

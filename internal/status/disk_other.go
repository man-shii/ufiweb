//go:build !linux

package status

func diskFree(string) (total, free uint64) { return 0, 0 }

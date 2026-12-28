//go:build !darwin || !cgo

package profiles

func credential(_ int, _, _ string) (string, error) { return "", errVault }

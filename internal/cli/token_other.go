//go:build !windows

package cli

func seal(data []byte) ([]byte, error)   { return data, nil }
func unseal(data []byte) ([]byte, error) { return data, nil }

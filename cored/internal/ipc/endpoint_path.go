package ipc

import (
	"fmt"
	"runtime"
	"strings"
)

// ValidateEndpoint checks UTF-8 bytes including the sockaddr_un NUL terminator.
// Defaults remain DIRECT paths; sandbox hosts must pass their container paths explicitly.
func ValidateEndpoint(endpoint string) error {
	return validateEndpointForOS(endpoint, runtime.GOOS)
}

func validateEndpointForOS(endpoint, goos string) error {
	if goos == "windows" {
		return nil
	}
	limit := 108
	if goos == "darwin" {
		limit = 104
	}
	if strings.ContainsRune(endpoint, 0) {
		return fmt.Errorf("socket path contains NUL")
	}
	if size := len(endpoint) + 1; size > limit {
		return fmt.Errorf("socket path requires %d UTF-8 bytes including terminator; limit is %d: use -socket with a shorter private path", size, limit)
	}
	return nil
}

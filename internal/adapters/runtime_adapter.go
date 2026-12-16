package adapters

import (
	"os"

	"github.com/lnrdll/ymr/internal/ports"
)

type runtimeAdapter struct{}

// NewRuntimeAdapter returns a RuntimePort backed by os.Getenv.
func NewRuntimeAdapter() ports.RuntimePort {
	return runtimeAdapter{}
}

func (runtimeAdapter) Getenv(key string) string {
	return os.Getenv(key)
}

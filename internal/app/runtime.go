package app

import "github.com/lnrdll/ymr/internal/ports"

func githubTokenWithRuntime(token string, runtimePort ports.RuntimePort) string {
	if token == "" {
		return runtimePort.Getenv("GITHUB_TOKEN")
	}

	return token
}

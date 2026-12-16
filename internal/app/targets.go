package app

import (
	"log/slog"
	"slices"
)

func filterTargets(specTargetIDs []string, overrideTargets []string) []string {
	if len(overrideTargets) == 0 {
		slog.Debug("Rendering all targets", "count", len(specTargetIDs))
		return specTargetIDs
	}

	var filtered []string
	for _, t := range overrideTargets {
		if slices.Contains(specTargetIDs, t) {
			filtered = append(filtered, t)
		} else {
			slog.Warn("Requested target not found in spec", "targetId", t)
		}
	}

	slog.Debug("Rendering specific targets", "targets", filtered)
	return filtered
}

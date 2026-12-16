// Package app orchestrates spec loading, validation, template rendering, and output.
package app

import (
	"fmt"
	"log/slog"

	"github.com/lnrdll/ymr/internal/domain/config"
	"github.com/lnrdll/ymr/internal/ports"
)

func validateTargets(validationPort ports.ValidationPort, targetsToRender []string, paramLookup map[string]map[string]any, paramsOverride map[string]any, validations []config.Validation) error {
	engine, err := validationPort.NewEngine(validations)
	if err != nil {
		return err
	}

	for _, targetID := range targetsToRender {
		params := resolveParamsForTarget(paramLookup, targetID, paramsOverride)

		slog.Debug("Running validations", "target", targetID)
		if err := engine.CheckTarget(targetID, params); err != nil {
			return fmt.Errorf("validation failed for target %q: %w", targetID, err)
		}
	}

	return nil
}

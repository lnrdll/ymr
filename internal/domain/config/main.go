// Package config defines ymr specification types and parameter parsing helpers.
package config

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
)

// BuildParamLookup builds a map from target ID to merged spec parameter values.
func BuildParamLookup(spec *SpecConfig) map[string]map[string]any {
	lookup := make(map[string]map[string]any)

	for _, paramSet := range spec.Parameters {
		for _, targetID := range paramSet.TargetID {
			if _, ok := lookup[targetID]; !ok {
				lookup[targetID] = make(map[string]any)
			}
			maps.Copy(lookup[targetID], paramSet.Values)
		}
	}

	return lookup
}

// ParseCLIParams parses key=value CLI parameter overrides into typed values.
func ParseCLIParams(params []string) (map[string]any, error) {
	overrides := make(map[string]any)

	for _, p := range params {
		parts := strings.SplitN(p, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid parameter format %q: expected key=value", p)
		}

		key := strings.TrimSpace(parts[0])
		val := parts[1]
		if key == "" {
			return nil, fmt.Errorf("invalid parameter format %q: key cannot be empty", p)
		}

		if i, err := strconv.ParseInt(val, 10, 64); err == nil {
			overrides[key] = i
		} else if b, err := strconv.ParseBool(val); err == nil {
			overrides[key] = b
		} else if f, err := strconv.ParseFloat(val, 64); err == nil {
			overrides[key] = f
		} else {
			overrides[key] = val
		}
	}

	return overrides, nil
}

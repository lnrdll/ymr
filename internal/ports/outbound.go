// Package ports defines outbound interfaces and shared transfer types for ymr.
package ports

import (
	"github.com/lnrdll/ymr/internal/domain/config"
)

// SourcePort loads specs, templates, parameters, and validation rules.
type SourcePort interface {
	// LoadSpec loads and parses the spec at specLocation.
	LoadSpec(specLocation string, token string) (*config.SpecConfig, error)
	// LoadSpecTemplate loads a template path relative to specLocation.
	LoadSpecTemplate(specLocation string, templatePath string, token string) ([]byte, error)
	// LoadTemplate loads a standalone template location.
	LoadTemplate(templateLocation string, token string) ([]byte, error)
	// LoadParams loads a YAML or JSON parameter mapping.
	LoadParams(location string, token string) (map[string]any, error)
	// LoadValidations loads a list of validation rules.
	LoadValidations(location string, token string) ([]config.Validation, error)
}

// ProcessorPort renders YAML template content with parameters.
type ProcessorPort interface {
	ProcessContent(templateContent []byte, params map[string]any, strict bool) (string, error)
}

// ValidationEnginePort evaluates compiled validation rules for a target.
type ValidationEnginePort interface {
	CheckTarget(targetID string, params map[string]any) error
}

// ValidationPort compiles validation rules into an executable engine.
type ValidationPort interface {
	NewEngine(validations []config.Validation) (ValidationEnginePort, error)
}

// OutputPort writes rendered YAML outputs to files or stdout.
type OutputPort interface {
	Write(outputs []RenderedOutput, terminalOutput bool, outputDir string) error
}

// RuntimePort reads process environment variables.
type RuntimePort interface {
	Getenv(key string) string
}

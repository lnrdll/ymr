package adapters

import (
	"github.com/lnrdll/ymr/internal/adapters/validation"
	"github.com/lnrdll/ymr/internal/domain/config"
	"github.com/lnrdll/ymr/internal/ports"
)

type validationAdapter struct{}

// NewValidationAdapter returns a ValidationPort backed by the validation package.
func NewValidationAdapter() ports.ValidationPort {
	return validationAdapter{}
}

func (validationAdapter) NewEngine(validations []config.Validation) (ports.ValidationEnginePort, error) {
	return validation.NewEngine(validations)
}

package adapters

import (
	"github.com/lnrdll/ymr/internal/adapters/processor"
	"github.com/lnrdll/ymr/internal/ports"
)

type processorAdapter struct{}

// NewProcessorAdapter returns a ProcessorPort backed by the processor package.
func NewProcessorAdapter() ports.ProcessorPort {
	return processorAdapter{}
}

func (processorAdapter) ProcessContent(templateContent []byte, params map[string]any, strict bool) (string, error) {
	return processor.ProcessContent(templateContent, params, strict)
}

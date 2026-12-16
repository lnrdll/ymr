package app

import (
	"github.com/lnrdll/ymr/internal/adapters"
	"github.com/lnrdll/ymr/internal/ports"
)

type appDeps struct {
	source     ports.SourcePort
	processor  ports.ProcessorPort
	validation ports.ValidationPort
	output     ports.OutputPort
	runtime    ports.RuntimePort
}

func newDefaultDeps() appDeps {
	return appDeps{
		source:     adapters.NewSourceAdapter(),
		processor:  adapters.NewProcessorAdapter(),
		validation: adapters.NewValidationAdapter(),
		output:     adapters.NewOutputAdapter(),
		runtime:    adapters.NewRuntimeAdapter(),
	}
}

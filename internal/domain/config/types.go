package config

// SpecConfig represents a parsed ymr spec.yaml document.
type SpecConfig struct {
	Templates   []string     `yaml:"templates"`
	TargetIDs   []string     `yaml:"targetIds"`
	Parameters  []ParamSet   `yaml:"parameters"`
	Validations []Validation `yaml:"validations"`
}

// ParamSet assigns parameter values to one or more target IDs.
type ParamSet struct {
	Values   map[string]any `yaml:"values"`
	TargetID []string       `yaml:"targetId"`
}

// Validation defines a CEL rule evaluated against target parameters.
type Validation struct {
	Rule     string   `yaml:"rule"`
	Message  string   `yaml:"message"`
	TargetID []string `yaml:"targetId"`
}

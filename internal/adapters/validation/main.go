// Package validation compiles and evaluates CEL validation rules.
package validation

import (
	"fmt"
	"log/slog"
	"slices"

	"cel.dev/cel-go/cel"
	"github.com/lnrdll/ymr/internal/domain/config"
)

type compiledValidation struct {
	rule      string
	message   string
	targetIDs []string
	program   cel.Program
}

// Engine holds compiled CEL validation rules.
type Engine struct {
	rules []compiledValidation
}

// NewEngine compiles validation rules into an executable Engine.
func NewEngine(validations []config.Validation) (*Engine, error) {
	slog.Debug("Compiling validation policies", "validations", len(validations))

	if len(validations) == 0 {
		return &Engine{rules: nil}, nil
	}

	env, err := cel.NewEnv(
		cel.Variable("params", cel.MapType(cel.StringType, cel.DynType)),
	)
	if err != nil {
		return nil, fmt.Errorf("create validation environment: %w", err)
	}

	compiled := make([]compiledValidation, 0, len(validations))
	for _, v := range validations {
		ast, issues := env.Compile(v.Rule)
		if issues.Err() != nil {
			return nil, fmt.Errorf("invalid validation rule %q: %w", v.Rule, issues.Err())
		}

		if ast.OutputType() != cel.BoolType {
			return nil, fmt.Errorf("rule %q must evaluate to a boolean, got %s", v.Rule, ast.OutputType())
		}

		prg, err := env.Program(ast)
		if err != nil {
			return nil, fmt.Errorf("validation creation error: %w", err)
		}

		compiled = append(compiled, compiledValidation{
			rule:      v.Rule,
			message:   v.Message,
			targetIDs: v.TargetID,
			program:   prg,
		})
	}

	return &Engine{rules: compiled}, nil
}

// CheckTarget evaluates every rule targeting targetID against params.
func (e *Engine) CheckTarget(targetID string, params map[string]any) error {
	slog.Debug("Executing validation policies", "validations", len(e.rules), "param_count", len(params), "target", targetID)

	if len(e.rules) == 0 {
		return nil
	}

	for _, rule := range e.rules {
		if len(rule.targetIDs) == 0 || !slices.Contains(rule.targetIDs, targetID) {
			continue
		}

		if err := runValidationRule(rule, params); err != nil {
			return err
		}
	}

	return nil
}

func runValidationRule(rule compiledValidation, params map[string]any) error {
	out, _, err := rule.program.Eval(map[string]any{"params": params})
	if err != nil {
		return fmt.Errorf("validation error for rule %q: %w", rule.rule, err)
	}

	val, ok := out.Value().(bool)
	if !ok {
		return fmt.Errorf("rule %q did not return a boolean value", rule.rule)
	}

	if !val {
		if rule.message == "" {
			return fmt.Errorf("validation failed: %s", rule.rule)
		}
		return fmt.Errorf("%s", rule.message)
	}

	return nil
}

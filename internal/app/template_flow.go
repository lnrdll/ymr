package app

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/lnrdll/ymr/internal/domain/config"
	"github.com/lnrdll/ymr/internal/ports"
)

type templateWalkOptions struct {
	specConfig       *config.SpecConfig
	specLocation     string
	token            string
	targets          []string
	paramLookup      map[string]map[string]any
	paramsOverride   map[string]any
	overrideTemplate string
	strict           bool
	warnOnStrict     bool
	onRendered       func(templatePath, templateNameOnly, templateExt, targetID, renderedYAML string)
}

func processTemplates(deps appDeps, opts templateWalkOptions) ([]ports.RenderedOutput, error) {
	var allOutputs []ports.RenderedOutput
	opts.warnOnStrict = true
	opts.onRendered = func(templatePath, templateNameOnly, templateExt, targetID, renderedYAML string) {
		outputFileName := fmt.Sprintf("%s-%s%s", targetID, templateNameOnly, templateExt)
		allOutputs = append(allOutputs, ports.RenderedOutput{
			TargetFile:   outputFileName,
			TemplateUsed: templatePath,
			Content:      renderedYAML,
		})
	}

	err := walkTemplateTargets(deps, opts)
	return allOutputs, err
}

func validateTemplates(deps appDeps, opts templateWalkOptions) error {
	opts.warnOnStrict = false
	opts.onRendered = func(string, string, string, string, string) {}
	return walkTemplateTargets(deps, opts)
}

func walkTemplateTargets(deps appDeps, opts templateWalkOptions) error {
	var errs []error

	for _, templatePath := range opts.specConfig.Templates {
		content, err := loadTemplateContent(deps.source, opts.specLocation, templatePath, opts.overrideTemplate, opts.token)
		if err != nil {
			if opts.strict {
				errs = append(errs, fmt.Errorf("loading template %q: %w", templatePath, err))
			}
			if !opts.strict || opts.warnOnStrict {
				slog.Warn("Skipping template due to load error", "template", templatePath, "error", err)
			}
			continue
		}

		templateBaseName := filepath.Base(templatePath)
		templateExt := filepath.Ext(templateBaseName)
		templateNameOnly := strings.TrimSuffix(templateBaseName, templateExt)

		for _, targetID := range opts.targets {
			params := resolveParamsForTarget(opts.paramLookup, targetID, opts.paramsOverride)

			renderedYAML, err := deps.processor.ProcessContent(content, params, opts.strict)
			if err != nil {
				if opts.strict {
					errs = append(errs, fmt.Errorf("processing template %q for target %q: %w", templatePath, targetID, err))
				}
				if !opts.strict || opts.warnOnStrict {
					slog.Warn("Skipping template/target due to processing error", "template", templatePath, "target", targetID, "error", err)
				}
				continue
			}

			opts.onRendered(templatePath, templateNameOnly, templateExt, targetID, renderedYAML)
		}
	}

	if opts.strict && len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

// loadTemplateContent resolves a --template override (spec mode or spec-less)
// against the working directory and a spec-listed template against the spec.
func loadTemplateContent(source ports.SourcePort, specLocation, templatePath, overrideTemplate, token string) ([]byte, error) {
	if overrideTemplate != "" {
		return source.LoadTemplate(templatePath, token)
	}
	return source.LoadSpecTemplate(specLocation, templatePath, token)
}

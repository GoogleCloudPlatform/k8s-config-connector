// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package preview

import (
	"encoding/json"
	"fmt"
	"strings"

	sigsyaml "sigs.k8s.io/yaml"
)

// AdoptionAction represents the classified outcome of previewing a local manifest against live GCP.
type AdoptionAction string

const (
	// AdoptionActionCreate means the resource was not found in GCP and would be created.
	AdoptionActionCreate AdoptionAction = "CREATE"
	// AdoptionActionNoOp means the resource exists in GCP and matches the manifest with no mutations.
	AdoptionActionNoOp AdoptionAction = "NO_OP"
	// AdoptionActionUpdate means the resource exists in GCP and would be updated in place.
	AdoptionActionUpdate AdoptionAction = "UPDATE"
	// AdoptionActionImmutableConflict means one or more immutable fields differ from live GCP state.
	AdoptionActionImmutableConflict AdoptionAction = "IMMUTABLE_CONFLICT"
	// AdoptionActionError means preview reconciliation failed with a non-blocked error.
	AdoptionActionError AdoptionAction = "ERROR"
)

// DiffOp indicates the operation for an individual field diff.
type DiffOp string

const (
	DiffOpAdd    DiffOp = "+"
	DiffOpRemove DiffOp = "-"
	DiffOpModify DiffOp = "!"
)

// FieldDiff represents a single planned change to a GCP resource field.
type FieldDiff struct {
	Op   DiffOp `json:"op" yaml:"op"`
	Path string `json:"path" yaml:"path"`
	Old  any    `json:"old,omitempty" yaml:"old,omitempty"`
	New  any    `json:"new,omitempty" yaml:"new,omitempty"`
}

// PlannedGCPCall summarizes a mutating GCP API call intercepted and blocked during dry-run preview.
type PlannedGCPCall struct {
	Method     string   `json:"method" yaml:"method"`
	URL        string   `json:"url" yaml:"url"`
	UpdateMask []string `json:"updateMask,omitempty" yaml:"updateMask,omitempty"`
}

// CAICheckResult captures the outcome of cross-checking --cai-name against the resolved GCP target.
type CAICheckResult struct {
	ExpectedCAIName string `json:"expectedCAIName" yaml:"expectedCAIName"`
	ResolvedTarget  string `json:"resolvedTarget,omitempty" yaml:"resolvedTarget,omitempty"`
	Status          string `json:"status" yaml:"status"`
	Message         string `json:"message,omitempty" yaml:"message,omitempty"`
}

// ResourceAdoptionResult holds the full dry-run adoption preview result for a single KCC resource.
type ResourceAdoptionResult struct {
	APIVersion      string           `json:"apiVersion" yaml:"apiVersion"`
	Kind            string           `json:"kind" yaml:"kind"`
	Namespace       string           `json:"namespace" yaml:"namespace"`
	Name            string           `json:"name" yaml:"name"`
	ControllerType  string           `json:"controllerType,omitempty" yaml:"controllerType,omitempty"`
	Action          AdoptionAction   `json:"action" yaml:"action"`
	LiveExists      bool             `json:"liveExists" yaml:"liveExists"`
	TargetResource  string           `json:"targetResource,omitempty" yaml:"targetResource,omitempty"`
	Diffs           []FieldDiff      `json:"diffs,omitempty" yaml:"diffs,omitempty"`
	ImmutableFields []string         `json:"immutableFields,omitempty" yaml:"immutableFields,omitempty"`
	PlannedCalls    []PlannedGCPCall `json:"plannedCalls,omitempty" yaml:"plannedCalls,omitempty"`
	Warnings        []string         `json:"warnings,omitempty" yaml:"warnings,omitempty"`
	Errors          []string         `json:"errors,omitempty" yaml:"errors,omitempty"`
	CAICheck        *CAICheckResult  `json:"caiCheck,omitempty" yaml:"caiCheck,omitempty"`
}

// AdoptionSummary aggregates action counts across all previewed resources.
type AdoptionSummary struct {
	Total             int `json:"total" yaml:"total"`
	NoOp              int `json:"noOp" yaml:"noOp"`
	Update            int `json:"update" yaml:"update"`
	Create            int `json:"create" yaml:"create"`
	ImmutableConflict int `json:"immutableConflict" yaml:"immutableConflict"`
	Error             int `json:"error" yaml:"error"`
}

// AdoptionReport is the top-level structured output for local-manifest adoption preview.
type AdoptionReport struct {
	Resources []ResourceAdoptionResult `json:"resources" yaml:"resources"`
	Summary   AdoptionSummary          `json:"summary" yaml:"summary"`
}

// ComputeSummary computes aggregate counts from report.Resources.
func (r *AdoptionReport) ComputeSummary() {
	s := AdoptionSummary{Total: len(r.Resources)}
	for _, res := range r.Resources {
		switch res.Action {
		case AdoptionActionNoOp:
			s.NoOp++
		case AdoptionActionUpdate:
			s.Update++
		case AdoptionActionCreate:
			s.Create++
		case AdoptionActionImmutableConflict:
			s.ImmutableConflict++
		case AdoptionActionError:
			s.Error++
		}
	}
	r.Summary = s
}

// HasErrors reports whether any resource in the report ended in a fatal ERROR outcome.
func (r *AdoptionReport) HasErrors() bool {
	if r == nil {
		return false
	}
	return r.Summary.Error > 0
}

// FormatAdoptionReport renders an AdoptionReport in "text", "json", or "yaml" format.
func FormatAdoptionReport(report *AdoptionReport, format string) (string, error) {
	if report == nil {
		return "", fmt.Errorf("cannot format nil adoption report")
	}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "text":
		return renderAdoptionText(report), nil
	case "json":
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshaling adoption report to JSON: %w", err)
		}
		return string(b) + "\n", nil
	case "yaml":
		b, err := sigsyaml.Marshal(report)
		if err != nil {
			return "", fmt.Errorf("marshaling adoption report to YAML: %w", err)
		}
		return string(b), nil
	default:
		return "", fmt.Errorf("unsupported format %q: must be one of text, json, yaml", format)
	}
}

func renderAdoptionText(report *AdoptionReport) string {
	var b strings.Builder
	b.WriteString("Config Connector Adoption Preview (read-only; no changes were made to GCP or Kubernetes)\n")

	for _, res := range report.Resources {
		b.WriteString("\n")
		sym := actionSymbol(res.Action)
		ctrl := ""
		if res.ControllerType != "" {
			ctrl = fmt.Sprintf(" (controller: %s)", res.ControllerType)
		}
		fmt.Fprintf(&b, "%s %s %s/%s [%s]%s\n", sym, res.Kind, res.Namespace, res.Name, res.Action, ctrl)
		if res.TargetResource != "" {
			fmt.Fprintf(&b, "  target: %s\n", res.TargetResource)
		}
		if res.CAICheck != nil {
			fmt.Fprintf(&b, "  cai-check [%s]: %s\n", res.CAICheck.Status, res.CAICheck.Message)
		}
		if len(res.ImmutableFields) > 0 {
			fmt.Fprintf(&b, "  IMMUTABLE FIELDS: %s\n", strings.Join(res.ImmutableFields, ", "))
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(&b, "  WARNING: %s\n", w)
		}
		for _, e := range res.Errors {
			fmt.Fprintf(&b, "  ERROR: %s\n", e)
		}
		if res.Action == AdoptionActionNoOp && len(res.Diffs) == 0 && len(res.Errors) == 0 {
			if res.LiveExists {
				b.WriteString("  No changes. Resource matches live GCP state and is safe to adopt.\n")
			} else {
				b.WriteString("  No GCP mutations planned (live GCP state was not verified; see warnings above).\n")
			}
		}
		for _, d := range res.Diffs {
			switch d.Op {
			case DiffOpAdd:
				fmt.Fprintf(&b, "  + %s: %s\n", d.Path, formatDiffValue(d.New))
			case DiffOpRemove:
				fmt.Fprintf(&b, "  - %s: %s\n", d.Path, formatDiffValue(d.Old))
			case DiffOpModify:
				fmt.Fprintf(&b, "  ! %s: %s -> %s\n", d.Path, formatDiffValue(d.Old), formatDiffValue(d.New))
			}
		}
		if len(res.PlannedCalls) > 0 {
			b.WriteString("  planned GCP calls (blocked):\n")
			for _, c := range res.PlannedCalls {
				if len(c.UpdateMask) > 0 {
					fmt.Fprintf(&b, "    - %s %s (updateMask=%s)\n", c.Method, c.URL, strings.Join(c.UpdateMask, ","))
				} else {
					fmt.Fprintf(&b, "    - %s %s\n", c.Method, c.URL)
				}
			}
		}
	}

	b.WriteString("\n")
	s := report.Summary
	fmt.Fprintf(&b, "Plan: %d no-op, %d to update, %d to create, %d immutable conflict, %d errors.\n",
		s.NoOp, s.Update, s.Create, s.ImmutableConflict, s.Error)
	return b.String()
}

func actionSymbol(action AdoptionAction) string {
	switch action {
	case AdoptionActionNoOp:
		return "="
	case AdoptionActionUpdate:
		return "~"
	case AdoptionActionCreate:
		return "+"
	case AdoptionActionImmutableConflict:
		return "!"
	case AdoptionActionError:
		return "x"
	default:
		return "?"
	}
}

func formatDiffValue(v any) string {
	if v == nil {
		return "null"
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(raw)
}

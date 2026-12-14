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

package label

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Mode controls how Config Connector reconciles Kubernetes labels against
// existing labels on the underlying GCP resource.
type Mode string

const (
	// ModeAuthoritative replaces all GCP resource labels with the labels
	// declared on the Config Connector resource (plus managed-by-cnrm).
	ModeAuthoritative Mode = k8s.LabelModeAuthoritative
	// ModeMerge preserves existing non-system GCP resource labels whose keys
	// are not declared on the Config Connector resource.
	ModeMerge Mode = k8s.LabelModeMerge
)

// Policy defines how desired labels are validated and merged with live GCP
// resource labels during reconciliation.
type Policy struct {
	Mode          Mode
	OwnedLabels   []string
	IgnoredLabels []string
}

type policyContextKey struct{}

// IsDefault reports whether p represents the default authoritative label
// reconciliation policy with no ownership or ignore patterns configured.
func (p Policy) IsDefault() bool {
	return (p.Mode == "" || p.Mode == ModeAuthoritative) &&
		len(p.OwnedLabels) == 0 &&
		len(p.IgnoredLabels) == 0
}

// Validate checks that p uses a valid mode, valid path.Match patterns, and does
// not combine mutually exclusive configuration options.
func (p Policy) Validate() error {
	mode := p.Mode
	if mode == "" {
		mode = ModeAuthoritative
	}
	switch mode {
	case ModeAuthoritative, ModeMerge:
	default:
		return fmt.Errorf("invalid value %q for annotation %s: must be %q or %q",
			p.Mode, k8s.LabelModeAnnotation, ModeAuthoritative, ModeMerge)
	}

	for _, pattern := range p.OwnedLabels {
		if err := validatePattern(k8s.OwnedLabelsAnnotation, pattern); err != nil {
			return err
		}
	}
	for _, pattern := range p.IgnoredLabels {
		if err := validatePattern(k8s.IgnoredLabelsAnnotation, pattern); err != nil {
			return err
		}
	}

	if len(p.OwnedLabels) > 0 && len(p.IgnoredLabels) > 0 {
		return fmt.Errorf("annotations %s and %s are mutually exclusive",
			k8s.OwnedLabelsAnnotation, k8s.IgnoredLabelsAnnotation)
	}
	if mode == ModeMerge && len(p.OwnedLabels) > 0 {
		return fmt.Errorf("annotation %s=%q cannot be combined with %s",
			k8s.LabelModeAnnotation, ModeMerge, k8s.OwnedLabelsAnnotation)
	}
	if mode == ModeMerge && len(p.IgnoredLabels) > 0 {
		return fmt.Errorf("annotation %s=%q cannot be combined with %s",
			k8s.LabelModeAnnotation, ModeMerge, k8s.IgnoredLabelsAnnotation)
	}

	return nil
}

// MatchesOwned reports whether key matches any configured OwnedLabels pattern.
func (p Policy) MatchesOwned(key string) bool {
	return matchesAny(p.OwnedLabels, key)
}

// MatchesIgnored reports whether key matches any configured IgnoredLabels pattern.
func (p Policy) MatchesIgnored(key string) bool {
	return matchesAny(p.IgnoredLabels, key)
}

// Apply evaluates p against desiredLabels and liveLabels, returning a fresh
// label map without mutating either input map.
func (p Policy) Apply(desiredLabels, liveLabels map[string]string, includeManagedByCNRM bool) (map[string]string, error) {
	if p.Mode == "" {
		p.Mode = ModeAuthoritative
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}

	desiredKeys := make([]string, 0, len(desiredLabels))
	for k := range desiredLabels {
		desiredKeys = append(desiredKeys, k)
	}
	slices.Sort(desiredKeys)

	for _, k := range desiredKeys {
		if IsSystemLabelKey(k) {
			continue
		}
		if len(p.OwnedLabels) > 0 && !p.MatchesOwned(k) {
			return nil, fmt.Errorf("label %q is not matched by %s", k, k8s.OwnedLabelsAnnotation)
		}
		if len(p.IgnoredLabels) > 0 && p.MatchesIgnored(k) {
			return nil, fmt.Errorf("label %q conflicts with %s", k, k8s.IgnoredLabelsAnnotation)
		}
	}

	res := make(map[string]string, len(desiredLabels)+1)
	switch {
	case p.Mode == ModeMerge:
		for k, v := range liveLabels {
			if !IsSystemLabelKey(k) {
				res[k] = v
			}
		}
	case len(p.OwnedLabels) > 0:
		for k, v := range liveLabels {
			if !IsSystemLabelKey(k) && !p.MatchesOwned(k) {
				res[k] = v
			}
		}
	case len(p.IgnoredLabels) > 0:
		for k, v := range liveLabels {
			if !IsSystemLabelKey(k) && p.MatchesIgnored(k) {
				res[k] = v
			}
		}
	}

	for k, v := range desiredLabels {
		res[k] = v
	}
	if includeManagedByCNRM {
		res[CnrmManagedKey] = "true"
	}

	return res, nil
}

// HasPolicyAnnotation reports whether annotations specifies a non-empty value
// for any label preservation policy annotation.
func HasPolicyAnnotation(annotations map[string]string) bool {
	if len(annotations) == 0 {
		return false
	}
	return annotations[k8s.LabelModeAnnotation] != "" ||
		annotations[k8s.OwnedLabelsAnnotation] != "" ||
		annotations[k8s.IgnoredLabelsAnnotation] != ""
}

// ParsePolicy parses and validates label preservation policy annotations.
// Unset or empty annotations default to ModeAuthoritative.
func ParsePolicy(annotations map[string]string) (Policy, error) {
	mode := ModeAuthoritative
	if rawMode := annotations[k8s.LabelModeAnnotation]; rawMode != "" {
		mode = Mode(rawMode)
	}

	owned, err := parsePatternList(k8s.OwnedLabelsAnnotation, annotations[k8s.OwnedLabelsAnnotation])
	if err != nil {
		return Policy{}, err
	}
	ignored, err := parsePatternList(k8s.IgnoredLabelsAnnotation, annotations[k8s.IgnoredLabelsAnnotation])
	if err != nil {
		return Policy{}, err
	}

	policy := Policy{
		Mode:          mode,
		OwnedLabels:   owned,
		IgnoredLabels: ignored,
	}
	if err := policy.Validate(); err != nil {
		return Policy{}, err
	}
	return policy, nil
}

// PolicyFromObject parses and validates the label preservation policy from obj's annotations.
// A nil object returns the default authoritative policy.
func PolicyFromObject(obj metav1.Object) (Policy, error) {
	if isNilObject(obj) {
		return Policy{Mode: ModeAuthoritative}, nil
	}
	return ParsePolicy(obj.GetAnnotations())
}

// ResolvePolicy resolves the effective label preservation policy by giving
// precedence to any non-empty policy annotation on the resource over fallback.
func ResolvePolicy(annotations map[string]string, fallback Policy) (Policy, error) {
	if HasPolicyAnnotation(annotations) {
		return ParsePolicy(annotations)
	}
	if fallback.Mode == "" {
		fallback.Mode = ModeAuthoritative
	}
	if err := fallback.Validate(); err != nil {
		return Policy{}, err
	}
	return fallback, nil
}

// WithPolicy returns a derived context carrying policy for downstream label reconciliation.
func WithPolicy(ctx context.Context, policy Policy) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, policyContextKey{}, policy)
}

// PolicyFromContext retrieves a label preservation policy previously attached via WithPolicy.
func PolicyFromContext(ctx context.Context) (Policy, bool) {
	if ctx == nil {
		return Policy{}, false
	}
	policy, ok := ctx.Value(policyContextKey{}).(Policy)
	return policy, ok
}

// PolicyFromContextOrObject returns the validated label preservation policy from
// ctx when present, falling back to parsing obj's annotations.
func PolicyFromContextOrObject(ctx context.Context, obj metav1.Object) (Policy, error) {
	if policy, ok := PolicyFromContext(ctx); ok {
		if policy.Mode == "" {
			policy.Mode = ModeAuthoritative
		}
		if err := policy.Validate(); err != nil {
			return Policy{}, err
		}
		return policy, nil
	}
	return PolicyFromObject(obj)
}

// GCPLabelsForObject resolves GCP labels from obj.GetLabels() (stripping KRM-prefixed
// labels) and obj's label preservation policy annotations against liveLabels.
// Always sets managed-by-cnrm="true".
func GCPLabelsForObject(obj metav1.Object, liveLabels map[string]string) (map[string]string, error) {
	policy, err := PolicyFromObject(obj)
	if err != nil {
		return nil, err
	}
	var desired map[string]string
	if !isNilObject(obj) {
		desired = removeLabelsWithKRMPrefix(obj.GetLabels())
	}
	return policy.Apply(desired, liveLabels, true)
}

// GCPLabelsForUpdate resolves GCP labels from obj.GetLabels() (stripping KRM-prefixed
// labels) using the label preservation policy from ctx (or obj's annotations) against
// liveLabels. Always sets managed-by-cnrm="true".
func GCPLabelsForUpdate(ctx context.Context, obj metav1.Object, liveLabels map[string]string) (map[string]string, error) {
	policy, err := PolicyFromContextOrObject(ctx, obj)
	if err != nil {
		return nil, err
	}
	var desired map[string]string
	if !isNilObject(obj) {
		desired = removeLabelsWithKRMPrefix(obj.GetLabels())
	}
	return policy.Apply(desired, liveLabels, true)
}

// SpecLabelsForObject resolves GCP labels from an explicit desiredLabels map (such as
// spec.labels, stripping any KRM-prefixed labels) using obj's policy annotations
// against liveLabels.
func SpecLabelsForObject(obj metav1.Object, desiredLabels, liveLabels map[string]string, includeManagedByCNRM bool) (map[string]string, error) {
	policy, err := PolicyFromObject(obj)
	if err != nil {
		return nil, err
	}
	desired := removeLabelsWithKRMPrefix(desiredLabels)
	return policy.Apply(desired, liveLabels, includeManagedByCNRM)
}

// SpecLabelsForUpdate resolves GCP labels from an explicit desiredLabels map (such as
// spec.labels, stripping any KRM-prefixed labels) using the policy from ctx (or obj's
// annotations) against liveLabels.
func SpecLabelsForUpdate(ctx context.Context, obj metav1.Object, desiredLabels, liveLabels map[string]string, includeManagedByCNRM bool) (map[string]string, error) {
	policy, err := PolicyFromContextOrObject(ctx, obj)
	if err != nil {
		return nil, err
	}
	desired := removeLabelsWithKRMPrefix(desiredLabels)
	return policy.Apply(desired, liveLabels, includeManagedByCNRM)
}

func parsePatternList(annotationKey, raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	patterns := make([]string, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return nil, fmt.Errorf("invalid value %q for annotation %s: contains empty pattern", raw, annotationKey)
		}
		if err := validatePattern(annotationKey, token); err != nil {
			return nil, err
		}
		patterns = append(patterns, token)
	}
	return patterns, nil
}

func validatePattern(annotationKey, pattern string) error {
	if pattern == "" || strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("invalid pattern %q for annotation %s: pattern must not be empty", pattern, annotationKey)
	}
	if pattern != strings.TrimSpace(pattern) {
		return fmt.Errorf("invalid pattern %q for annotation %s: pattern must not have leading or trailing whitespace", pattern, annotationKey)
	}
	if strings.Contains(pattern, "/") {
		return fmt.Errorf("invalid pattern %q for annotation %s: '/' is not allowed in GCP label keys", pattern, annotationKey)
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return fmt.Errorf("invalid pattern %q for annotation %s: %w", pattern, annotationKey, err)
	}
	return nil
}

func matchesAny(patterns []string, key string) bool {
	for _, pattern := range patterns {
		matched, err := path.Match(pattern, key)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func isNilObject(obj metav1.Object) bool {
	if obj == nil {
		return true
	}
	rv := reflect.ValueOf(obj)
	return rv.Kind() == reflect.Ptr && rv.IsNil()
}

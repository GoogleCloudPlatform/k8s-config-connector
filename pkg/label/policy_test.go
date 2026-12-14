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

package label_test

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestIsSystemLabelKey(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{key: label.CnrmManagedKey, want: true},
		{key: label.LeaseHolderKey, want: true},
		{key: label.LeaseExpirationKey, want: true},
		{key: "app", want: false},
		{key: "cnrm-custom", want: false},
		{key: "", want: false},
	}
	for _, tc := range tests {
		if got := label.IsSystemLabelKey(tc.key); got != tc.want {
			t.Errorf("IsSystemLabelKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestParsePolicy(t *testing.T) {
	tests := []struct {
		name        string
		annotations map[string]string
		want        label.Policy
		wantDefault bool
		wantErrSub  string
	}{
		{
			name:        "nil annotations defaults to authoritative",
			annotations: nil,
			want:        label.Policy{Mode: label.ModeAuthoritative},
			wantDefault: true,
		},
		{
			name: "empty strings default to authoritative",
			annotations: map[string]string{
				k8s.LabelModeAnnotation:     "",
				k8s.OwnedLabelsAnnotation:   "",
				k8s.IgnoredLabelsAnnotation: "",
			},
			want:        label.Policy{Mode: label.ModeAuthoritative},
			wantDefault: true,
		},
		{
			name: "explicit authoritative",
			annotations: map[string]string{
				k8s.LabelModeAnnotation: k8s.LabelModeAuthoritative,
			},
			want:        label.Policy{Mode: label.ModeAuthoritative},
			wantDefault: true,
		},
		{
			name: "merge mode",
			annotations: map[string]string{
				k8s.LabelModeAnnotation: k8s.LabelModeMerge,
			},
			want:        label.Policy{Mode: label.ModeMerge},
			wantDefault: false,
		},
		{
			name: "owned-labels with trimming and glob patterns",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: " app-*, env , team-? , [a-z]-tier ",
			},
			want: label.Policy{
				Mode:        label.ModeAuthoritative,
				OwnedLabels: []string{"app-*", "env", "team-?", "[a-z]-tier"},
			},
			wantDefault: false,
		},
		{
			name: "owned-labels with explicit authoritative mode",
			annotations: map[string]string{
				k8s.LabelModeAnnotation:   k8s.LabelModeAuthoritative,
				k8s.OwnedLabelsAnnotation: "app-*",
			},
			want: label.Policy{
				Mode:        label.ModeAuthoritative,
				OwnedLabels: []string{"app-*"},
			},
		},
		{
			name: "ignored-labels with trimming and patterns",
			annotations: map[string]string{
				k8s.IgnoredLabelsAnnotation: "finops-*, billing-*, goog-*",
			},
			want: label.Policy{
				Mode:          label.ModeAuthoritative,
				IgnoredLabels: []string{"finops-*", "billing-*", "goog-*"},
			},
		},
		{
			name: "case-sensitive mode rejects Merge",
			annotations: map[string]string{
				k8s.LabelModeAnnotation: "Merge",
			},
			wantErrSub: "invalid value",
		},
		{
			name: "whitespace around mode rejected",
			annotations: map[string]string{
				k8s.LabelModeAnnotation: " merge ",
			},
			wantErrSub: "invalid value",
		},
		{
			name: "unknown mode rejected",
			annotations: map[string]string{
				k8s.LabelModeAnnotation: "preserve",
			},
			wantErrSub: "invalid value",
		},
		{
			name: "whitespace-only owned-labels rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: "   ",
			},
			wantErrSub: "empty pattern",
		},
		{
			name: "trailing comma rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: "foo*,",
			},
			wantErrSub: "empty pattern",
		},
		{
			name: "leading comma rejected",
			annotations: map[string]string{
				k8s.IgnoredLabelsAnnotation: ",foo*",
			},
			wantErrSub: "empty pattern",
		},
		{
			name: "double comma rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: "foo*,,bar*",
			},
			wantErrSub: "empty pattern",
		},
		{
			name: "slash in pattern rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: "example.com/foo*",
			},
			wantErrSub: "'/' is not allowed",
		},
		{
			name: "bad path.Match pattern unclosed bracket rejected",
			annotations: map[string]string{
				k8s.IgnoredLabelsAnnotation: "[unclosed",
			},
			wantErrSub: "syntax error in pattern",
		},
		{
			name: "bad path.Match pattern trailing backslash rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation: `foo\`,
			},
			wantErrSub: "syntax error in pattern",
		},
		{
			name: "merge combined with owned-labels rejected",
			annotations: map[string]string{
				k8s.LabelModeAnnotation:   k8s.LabelModeMerge,
				k8s.OwnedLabelsAnnotation: "app-*",
			},
			wantErrSub: "cannot be combined",
		},
		{
			name: "merge combined with ignored-labels rejected",
			annotations: map[string]string{
				k8s.LabelModeAnnotation:     k8s.LabelModeMerge,
				k8s.IgnoredLabelsAnnotation: "finops-*",
			},
			wantErrSub: "cannot be combined",
		},
		{
			name: "owned-labels combined with ignored-labels rejected",
			annotations: map[string]string{
				k8s.OwnedLabelsAnnotation:   "app-*",
				k8s.IgnoredLabelsAnnotation: "finops-*",
			},
			wantErrSub: "mutually exclusive",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := label.ParsePolicy(tc.annotations)
			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("ParsePolicy(%v) succeeded with %+v, want error containing %q", tc.annotations, got, tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("ParsePolicy(%v) error = %q, want substring %q", tc.annotations, err.Error(), tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsePolicy(%v) unexpected error: %v", tc.annotations, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParsePolicy(%v) = %+v, want %+v", tc.annotations, got, tc.want)
			}
			if got.IsDefault() != tc.wantDefault {
				t.Errorf("IsDefault() = %v, want %v", got.IsDefault(), tc.wantDefault)
			}
		})
	}
}

func TestPolicyApply(t *testing.T) {
	tests := []struct {
		name                 string
		policy               label.Policy
		desired              map[string]string
		live                 map[string]string
		includeManagedByCNRM bool
		want                 map[string]string
		wantErrSub           string
	}{
		{
			name:                 "default authoritative replaces external labels",
			policy:               label.Policy{},
			desired:              map[string]string{"app": "web"},
			live:                 map[string]string{"app": "old", "finops": "team-a", "managed-by-cnrm": "true"},
			includeManagedByCNRM: true,
			want:                 map[string]string{"app": "web", "managed-by-cnrm": "true"},
		},
		{
			name:                 "merge mode preserves external labels and overrides matching keys",
			policy:               label.Policy{Mode: label.ModeMerge},
			desired:              map[string]string{"app": "web-v2", "empty": ""},
			live:                 map[string]string{"app": "web-v1", "finops": "team-a", "cost-center": "eng"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app":             "web-v2",
				"empty":           "",
				"finops":          "team-a",
				"cost-center":     "eng",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:                 "merge mode keeps removed KRM key untouched in GCP",
			policy:               label.Policy{Mode: label.ModeMerge},
			desired:              map[string]string{},
			live:                 map[string]string{"previously-krm": "v1", "finops": "team-a", "managed-by-cnrm": "true"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"previously-krm":  "v1",
				"finops":          "team-a",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:                 "merge mode skips stale lease keys from live while keeping active lease keys from desired",
			policy:               label.Policy{Mode: label.ModeMerge},
			desired:              map[string]string{"app": "web", label.LeaseHolderKey: "owner-new", label.LeaseExpirationKey: "9999"},
			live:                 map[string]string{"finops": "team-a", label.LeaseHolderKey: "owner-old", label.LeaseExpirationKey: "1111"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app":                    "web",
				"finops":                 "team-a",
				label.LeaseHolderKey:     "owner-new",
				label.LeaseExpirationKey: "9999",
				"managed-by-cnrm":        "true",
			},
		},
		{
			name:                 "merge mode does not resurrect stale lease keys when lease disabled",
			policy:               label.Policy{Mode: label.ModeMerge},
			desired:              map[string]string{"app": "web"},
			live:                 map[string]string{"finops": "team-a", label.LeaseHolderKey: "owner-old", label.LeaseExpirationKey: "1111"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app":             "web",
				"finops":          "team-a",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:                 "owned-labels deletes removed owned keys and preserves non-owned live keys",
			policy:               label.Policy{OwnedLabels: []string{"app-*", "env"}},
			desired:              map[string]string{"app-name": "billing", "env": "prod"},
			live:                 map[string]string{"app-name": "old", "app-removed": "gone", "finops": "team-a", "goog-dataplex": "1"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app-name":        "billing",
				"env":             "prod",
				"finops":          "team-a",
				"goog-dataplex":   "1",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:                 "owned-labels exempts system and lease keys in desired",
			policy:               label.Policy{OwnedLabels: []string{"app-*"}},
			desired:              map[string]string{"app-tier": "frontend", label.CnrmManagedKey: "true", label.LeaseHolderKey: "ns-1", label.LeaseExpirationKey: "12345"},
			live:                 map[string]string{"finops": "team-a"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app-tier":               "frontend",
				"finops":                 "team-a",
				label.CnrmManagedKey:     "true",
				label.LeaseHolderKey:     "ns-1",
				label.LeaseExpirationKey: "12345",
			},
		},
		{
			name:                 "owned-labels rejects unowned desired key deterministically",
			policy:               label.Policy{OwnedLabels: []string{"app-*"}},
			desired:              map[string]string{"zebra": "1", "alpha": "2", "app-ok": "3"},
			live:                 map[string]string{"finops": "team-a"},
			includeManagedByCNRM: true,
			wantErrSub:           `label "alpha" is not matched by cnrm.cloud.google.com/owned-labels`,
		},
		{
			name:                 "ignored-labels preserves matching live keys and deletes non-ignored absent keys",
			policy:               label.Policy{IgnoredLabels: []string{"finops-*", "goog-*"}},
			desired:              map[string]string{"app": "web"},
			live:                 map[string]string{"app": "old", "removed-kcc": "gone", "finops-owner": "team-a", "goog-managed": "yes"},
			includeManagedByCNRM: true,
			want: map[string]string{
				"app":             "web",
				"finops-owner":    "team-a",
				"goog-managed":    "yes",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:                 "ignored-labels rejects conflicting desired key deterministically",
			policy:               label.Policy{IgnoredLabels: []string{"finops-*"}},
			desired:              map[string]string{"finops-z": "1", "finops-a": "2", "app": "web"},
			live:                 nil,
			includeManagedByCNRM: true,
			wantErrSub:           `label "finops-a" conflicts with cnrm.cloud.google.com/ignored-labels`,
		},
		{
			name:                 "includeManagedByCNRM false omits managed-by-cnrm",
			policy:               label.Policy{Mode: label.ModeMerge},
			desired:              map[string]string{"app": "web"},
			live:                 map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			includeManagedByCNRM: false,
			want:                 map[string]string{"app": "web", "finops": "team-a"},
		},
		{
			name:                 "programmatically invalid policy fails Apply",
			policy:               label.Policy{Mode: label.ModeMerge, OwnedLabels: []string{"app-*"}},
			desired:              map[string]string{"app-a": "1"},
			live:                 nil,
			includeManagedByCNRM: true,
			wantErrSub:           "cannot be combined",
		},
		{
			name:                 "programmatically untrimmed pattern fails Apply",
			policy:               label.Policy{OwnedLabels: []string{" app-* "}},
			desired:              map[string]string{"app-a": "1"},
			live:                 nil,
			includeManagedByCNRM: true,
			wantErrSub:           "leading or trailing whitespace",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origDesired := maps.Clone(tc.desired)
			origLive := maps.Clone(tc.live)

			got, err := tc.policy.Apply(tc.desired, tc.live, tc.includeManagedByCNRM)

			// Verify non-mutation of input maps.
			if !maps.Equal(tc.desired, origDesired) {
				t.Errorf("Apply mutated desiredLabels: got %v, orig %v", tc.desired, origDesired)
			}
			if !maps.Equal(tc.live, origLive) {
				t.Errorf("Apply mutated liveLabels: got %v, orig %v", tc.live, origLive)
			}

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Apply() succeeded with %v, want error containing %q", got, tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Apply() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("Apply() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Apply() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolvePolicyAndContextHelpers(t *testing.T) {
	mergeFallback := label.Policy{Mode: label.ModeMerge}

	t.Run("fallback used when annotations unset or empty", func(t *testing.T) {
		if label.HasPolicyAnnotation(nil) {
			t.Errorf("HasPolicyAnnotation(nil) = true, want false")
		}
		if label.HasPolicyAnnotation(map[string]string{k8s.LabelModeAnnotation: ""}) {
			t.Errorf("HasPolicyAnnotation(empty) = true, want false")
		}
		got, err := label.ResolvePolicy(map[string]string{"unrelated": "val"}, mergeFallback)
		if err != nil {
			t.Fatalf("ResolvePolicy unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, mergeFallback) {
			t.Errorf("ResolvePolicy = %+v, want %+v", got, mergeFallback)
		}
	})

	t.Run("explicit authoritative resource annotation overrides merge fallback", func(t *testing.T) {
		ann := map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeAuthoritative}
		if !label.HasPolicyAnnotation(ann) {
			t.Errorf("HasPolicyAnnotation = false, want true")
		}
		got, err := label.ResolvePolicy(ann, mergeFallback)
		if err != nil {
			t.Fatalf("ResolvePolicy unexpected error: %v", err)
		}
		if !got.IsDefault() {
			t.Errorf("ResolvePolicy = %+v, want default authoritative", got)
		}
	})

	t.Run("context roundtrip and PolicyFromContextOrObject", func(t *testing.T) {
		if _, ok := label.PolicyFromContext(nil); ok {
			t.Errorf("PolicyFromContext(nil) = ok, want false")
		}
		if _, ok := label.PolicyFromContext(context.Background()); ok {
			t.Errorf("PolicyFromContext(empty) = ok, want false")
		}

		ctx := label.WithPolicy(context.Background(), mergeFallback)
		got, ok := label.PolicyFromContext(ctx)
		if !ok || !reflect.DeepEqual(got, mergeFallback) {
			t.Fatalf("PolicyFromContext = (%+v, %v), want (%+v, true)", got, ok, mergeFallback)
		}

		obj := &unstructured.Unstructured{}
		obj.SetAnnotations(map[string]string{k8s.OwnedLabelsAnnotation: "app-*"})
		fromCtx, err := label.PolicyFromContextOrObject(ctx, obj)
		if err != nil {
			t.Fatalf("PolicyFromContextOrObject unexpected error: %v", err)
		}
		if !reflect.DeepEqual(fromCtx, mergeFallback) {
			t.Errorf("PolicyFromContextOrObject(ctx, obj) = %+v, want ctx policy %+v", fromCtx, mergeFallback)
		}

		fromObj, err := label.PolicyFromContextOrObject(context.Background(), obj)
		if err != nil {
			t.Fatalf("PolicyFromContextOrObject unexpected error: %v", err)
		}
		if !reflect.DeepEqual(fromObj.OwnedLabels, []string{"app-*"}) {
			t.Errorf("PolicyFromContextOrObject(emptyCtx, obj) = %+v, want owned-labels [app-*]", fromObj)
		}
	})
}

func TestObjectAndSpecHelpers(t *testing.T) {
	t.Run("nil and typed-nil object safety", func(t *testing.T) {
		var typedNil *unstructured.Unstructured
		got, err := label.GCPLabelsForObject(nil, map[string]string{"finops": "team-a"})
		if err != nil {
			t.Fatalf("GCPLabelsForObject(nil) error: %v", err)
		}
		want := map[string]string{"managed-by-cnrm": "true"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GCPLabelsForObject(nil) = %v, want %v", got, want)
		}

		got, err = label.GCPLabelsForObject(typedNil, map[string]string{"finops": "team-a"})
		if err != nil {
			t.Fatalf("GCPLabelsForObject(typedNil) error: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GCPLabelsForObject(typedNil) = %v, want %v", got, want)
		}

		ctx := label.WithPolicy(context.Background(), label.Policy{Mode: label.ModeMerge})
		got, err = label.GCPLabelsForUpdate(ctx, nil, map[string]string{"finops": "team-a"})
		if err != nil {
			t.Fatalf("GCPLabelsForUpdate(ctx, nil) error: %v", err)
		}
		wantMerge := map[string]string{"finops": "team-a", "managed-by-cnrm": "true"}
		if !reflect.DeepEqual(got, wantMerge) {
			t.Errorf("GCPLabelsForUpdate(ctx, nil) = %v, want %v", got, wantMerge)
		}
	})

	t.Run("KRM-prefixed labels stripped before owned-labels validation", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetAnnotations(map[string]string{
			k8s.OwnedLabelsAnnotation: "app-*",
		})
		u.SetLabels(map[string]string{
			"app.kubernetes.io/managed-by": "argocd",
			"argocd.argoproj.io/instance":  "my-app",
			"app-env":                      "prod",
		})
		got, err := label.GCPLabelsForObject(u, map[string]string{
			"app-old": "removed",
			"finops":  "team-a",
		})
		if err != nil {
			t.Fatalf("GCPLabelsForObject unexpected error: %v", err)
		}
		want := map[string]string{
			"app-env":         "prod",
			"finops":          "team-a",
			"managed-by-cnrm": "true",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GCPLabelsForObject = %v, want %v", got, want)
		}
	})

	t.Run("SpecLabelsForObject and SpecLabelsForUpdate", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetAnnotations(map[string]string{
			k8s.IgnoredLabelsAnnotation: "finops-*",
		})
		desired := map[string]string{
			"app":              "analytics",
			"example.io/owner": "krm-only",
		}
		live := map[string]string{
			"finops-cost":     "team-data",
			"stale-kcc-label": "old",
		}

		got, err := label.SpecLabelsForObject(u, desired, live, true)
		if err != nil {
			t.Fatalf("SpecLabelsForObject unexpected error: %v", err)
		}
		want := map[string]string{
			"app":             "analytics",
			"finops-cost":     "team-data",
			"managed-by-cnrm": "true",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("SpecLabelsForObject = %v, want %v", got, want)
		}

		ctx := label.WithPolicy(context.Background(), label.Policy{Mode: label.ModeMerge})
		gotCtx, err := label.SpecLabelsForUpdate(ctx, u, desired, live, false)
		if err != nil {
			t.Fatalf("SpecLabelsForUpdate unexpected error: %v", err)
		}
		wantCtx := map[string]string{
			"app":             "analytics",
			"finops-cost":     "team-data",
			"stale-kcc-label": "old",
		}
		if !reflect.DeepEqual(gotCtx, wantCtx) {
			t.Errorf("SpecLabelsForUpdate = %v, want %v", gotCtx, wantCtx)
		}
	})
}

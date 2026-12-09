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

package cais

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis"
	loggingv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/objects"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func mustParseYAMLObjects(t *testing.T, yamlText string) []*unstructured.Unstructured {
	t.Helper()
	objs, err := objects.ParseObjectsFromStream(strings.NewReader(yamlText))
	if err != nil {
		t.Fatalf("ParseObjectsFromStream failed: %v", err)
	}
	return objs
}

func mustParseSingleYAML(t *testing.T, yamlText string) *unstructured.Unstructured {
	t.Helper()
	objs := mustParseYAMLObjects(t, yamlText)
	if len(objs) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objs))
	}
	return objs[0]
}

type fakeProjectNumberResolver struct {
	numbers map[string]string
	err     error
	calls   atomic.Int32
}

func (f *fakeProjectNumberResolver) ResolveProjectNumber(_ context.Context, projectID string) (string, error) {
	f.calls.Add(1)
	if f.err != nil {
		return "", f.err
	}
	return f.numbers[projectID], nil
}

type fakeSchemaRevisionResolver struct {
	revisions map[string]string
	err       error
	calls     atomic.Int32
}

func (f *fakeSchemaRevisionResolver) ResolveSchemaRevision(_ context.Context, projectID, schemaID string) (string, error) {
	f.calls.Add(1)
	if f.err != nil {
		return "", f.err
	}
	return f.revisions[projectID+"/"+schemaID], nil
}

func TestIsValidProjectNumber(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{input: "1", want: true},
		{input: "123456789012", want: true},
		{input: "9223372036854775807", want: true},  // math.MaxInt64
		{input: "9223372036854775808", want: false}, // math.MaxInt64 + 1
		{input: "12345678901234567890", want: false},
		{input: "", want: false},
		{input: "0", want: false},
		{input: "012345", want: false},
		{input: "-12345", want: false},
		{input: "123-abc", want: false},
		{input: "my-proj-123", want: false},
		{input: " 12345 ", want: false},
	}

	for _, tc := range tests {
		if got := IsValidProjectNumber(tc.input); got != tc.want {
			t.Errorf("IsValidProjectNumber(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestIsValidSingleSegment(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{input: "my-bucket", want: true},
		{input: "my.example_bucket-123", want: true},
		{input: "abc123ef", want: true},
		{input: "MySchema_v1.2~beta+1%20", want: true},
		{input: "a", want: true},
		{input: "", want: false},
		{input: ".", want: false},
		{input: "..", want: false},
		{input: "my bucket", want: false},
		{input: " leading", want: false},
		{input: "trailing ", want: false},
		{input: "my\tbucket", want: false},
		{input: "my\nbucket", want: false},
		{input: "my\rbucket", want: false},
		{input: "my\u00a0bucket", want: false},
		{input: "my\u3000bucket", want: false},
		{input: "my\x00bucket", want: false},
		{input: "my\x1bbucket", want: false},
		{input: "my\x7fbucket", want: false},
		{input: "a/b", want: false},
		{input: "a?b", want: false},
		{input: "a#b", want: false},
	}

	for _, tc := range tests {
		if got := isValidSingleSegment(tc.input); got != tc.want {
			t.Errorf("isValidSingleSegment(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestParseProjectNumberMappingsAndStaticResolver(t *testing.T) {
	mappings, err := ParseProjectNumberMappings([]string{
		"my-project=123456789012",
		"projects/other-project=projects/987654321098",
	})
	if err != nil {
		t.Fatalf("ParseProjectNumberMappings returned unexpected error: %v", err)
	}

	resolver, err := NewStaticProjectNumberResolver(mappings)
	if err != nil {
		t.Fatalf("NewStaticProjectNumberResolver returned unexpected error: %v", err)
	}

	ctx := context.Background()
	cases := []struct {
		in   string
		want string
	}{
		{in: "my-project", want: "123456789012"},
		{in: "projects/my-project", want: "123456789012"},
		{in: "other-project", want: "987654321098"},
		{in: "555555555555", want: "555555555555"},
		{in: "unknown-project", want: ""},
	}
	for _, tc := range cases {
		got, err := resolver.ResolveProjectNumber(ctx, tc.in)
		if err != nil {
			t.Fatalf("ResolveProjectNumber(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ResolveProjectNumber(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// Idempotent identical duplicates succeed in both ParseProjectNumberMappings and NewStaticProjectNumberResolver.
	idempotentMappings, err := ParseProjectNumberMappings([]string{
		"my-project=123456789012",
		"projects/my-project=projects/123456789012",
	})
	if err != nil {
		t.Fatalf("ParseProjectNumberMappings(idempotent duplicates) unexpected error: %v", err)
	}
	if len(idempotentMappings) != 1 || idempotentMappings["my-project"] != "123456789012" {
		t.Errorf("idempotentMappings = %v, want map[my-project:123456789012]", idempotentMappings)
	}
	idempotentResolver, err := NewStaticProjectNumberResolver(map[string]string{
		"my-project":          "123456789012",
		"projects/my-project": "projects/123456789012",
	})
	if err != nil {
		t.Fatalf("NewStaticProjectNumberResolver(idempotent duplicates) unexpected error: %v", err)
	}
	if got, err := idempotentResolver.ResolveProjectNumber(ctx, "my-project"); err != nil || got != "123456789012" {
		t.Errorf("idempotentResolver.ResolveProjectNumber got (%q, %v), want (%q, nil)", got, err, "123456789012")
	}

	// Conflicting duplicates fail deterministically.
	conflictEntries := [][]string{
		{"my-project=111111111111", "my-project=222222222222"},
		{"my-project=111111111111", "projects/my-project=222222222222"},
	}
	for _, entries := range conflictEntries {
		_, err := ParseProjectNumberMappings(entries)
		if err == nil {
			t.Errorf("ParseProjectNumberMappings(%v) expected conflict error, got nil", entries)
		} else if !strings.Contains(err.Error(), "conflicting") || !strings.Contains(err.Error(), "my-project") {
			t.Errorf("ParseProjectNumberMappings(%v) error = %q, want substring 'conflicting' and 'my-project'", entries, err.Error())
		}
	}

	wantStaticConflict := `conflicting project number mappings for project "my-project": "111111111111" vs "222222222222"`
	for i := 0; i < 20; i++ {
		_, err := NewStaticProjectNumberResolver(map[string]string{
			"my-project":          "111111111111",
			"projects/my-project": "222222222222",
		})
		if err == nil {
			t.Fatalf("iteration %d: expected conflict error, got nil", i)
		}
		if err.Error() != wantStaticConflict {
			t.Fatalf("iteration %d: error = %q, want deterministic %q", i, err.Error(), wantStaticConflict)
		}
	}

	invalidProjectIDs := []string{
		"",
		"a/b",
		"projects/",
		"projects/ my-project",
		"projects/\tmy-project",
		"my project",
		"my\tproject",
		"my\u00a0project",
		"my\x00project",
		"my-project?foo",
		"my-project#frag",
		".",
		"..",
		"projects/..",
	}
	for _, badID := range invalidProjectIDs {
		if _, err := ParseProjectNumberMappings([]string{badID + "=123456789012"}); err == nil {
			t.Errorf("ParseProjectNumberMappings(%q) expected error, got nil", badID+"=123456789012")
		}
		if _, err := NewStaticProjectNumberResolver(map[string]string{badID: "123456789012"}); err == nil {
			t.Errorf("NewStaticProjectNumberResolver(%q) expected error, got nil", badID)
		}
	}

	invalidEntries := [][]string{
		{"missing-equals"},
		{"my-project="},
		{"my-project=012345"},
		{"my-project=0"},
		{"my-project=abc123"},
		{"my-project?x=1=123456789012"},
	}
	for _, entries := range invalidEntries {
		if _, err := ParseProjectNumberMappings(entries); err == nil {
			t.Errorf("ParseProjectNumberMappings(%v) expected error, got nil", entries)
		}
	}

	if _, err := NewStaticProjectNumberResolver(map[string]string{"my-project": "012345"}); err == nil {
		t.Errorf("NewStaticProjectNumberResolver expected error for leading-zero project number, got nil")
	}
}

func TestMapper_StorageBucket(t *testing.T) {
	ctx := context.Background()
	mapper := NewMapper()

	// Verify underlying StorageBucketIdentity.String() remains unchanged for KCC externalRef compatibility.
	id := &storagev1beta1.StorageBucketIdentity{Project: "my-project", Bucket: "my-bucket"}
	if got, want := id.String(), "projects/my-project/buckets/my-bucket"; got != want {
		t.Fatalf("StorageBucketIdentity.String() = %q, want %q", got, want)
	}

	tests := []struct {
		name          string
		yaml          string
		wantURL       string
		wantErrSubstr string
	}{
		{
			name: "standard bucket with project annotation",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: my-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`,
			wantURL: "//storage.googleapis.com/my-bucket",
		},
		{
			name: "bucket with spec.resourceID override",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: actual-gcs-bucket
`,
			wantURL: "//storage.googleapis.com/actual-gcs-bucket",
		},
		{
			name: "valid bucket with dots and underscores",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: my.example_bucket-123
`,
			wantURL: "//storage.googleapis.com/my.example_bucket-123",
		},
		{
			name: "offline bucket without project annotation falls back to metadata.name",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: projectless-bucket
  namespace: default
spec: {}
`,
			wantURL: "//storage.googleapis.com/projectless-bucket",
		},
		{
			name: "offline bucket without project annotation falls back to spec.resourceID",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: projectless-resource-id-bucket
`,
			wantURL: "//storage.googleapis.com/projectless-resource-id-bucket",
		},
		{
			name: "invalid bucket name containing slash returns error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: invalid/bucket/name
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with internal space returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: "my bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with tab returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: "my\tbucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with query delimiter returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: "my?bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with fragment delimiter returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: "my#bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with dot-segment returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: ".."
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket with whitespace-only resourceID returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
spec:
  resourceID: "   "
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "projectless bucket missing both resourceID and metadata.name returns missing name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata: {}
spec: {}
`,
			wantURL:       "unknown",
			wantErrSubstr: "missing StorageBucket name",
		},
		{
			name: "with-project bucket with internal space returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: "my bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "with-project bucket containing slash returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: "invalid/bucket/name"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "with-project bucket containing tab returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: "my\tbucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "with-project bucket containing query delimiter returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: "my?bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "with-project bucket containing fragment delimiter returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: "my#bucket"
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
		{
			name: "with-project bucket containing dot-segment returns invalid bucket name error",
			yaml: `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: k8s-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: ".."
`,
			wantURL:       "unknown",
			wantErrSubstr: "invalid StorageBucket name",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL {
				t.Errorf("CAISURL = %q, want %q (error=%q)", res.CAISURL, tc.wantURL, res.Error)
			}
			if tc.wantErrSubstr != "" {
				if !strings.Contains(res.Error, tc.wantErrSubstr) {
					t.Errorf("Error = %q, want substring %q", res.Error, tc.wantErrSubstr)
				}
				if strings.Contains(res.Error, "cannot resolve project") {
					t.Errorf("Error = %q, must not fall through to 'cannot resolve project'", res.Error)
				}
			} else if res.Error != "" {
				t.Errorf("expected empty error, got %q", res.Error)
			}
		})
	}

	for _, withProject := range []bool{false, true} {
		name := "projectless control char rejected"
		if withProject {
			name = "with-project control char rejected"
		}
		t.Run(name, func(t *testing.T) {
			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "storage.cnrm.cloud.google.com/v1beta1",
					"kind":       "StorageBucket",
					"metadata": map[string]any{
						"name":      "k8s-bucket",
						"namespace": "default",
					},
					"spec": map[string]any{
						"resourceID": "my\x00bucket",
					},
				},
			}
			if withProject {
				u.SetAnnotations(map[string]string{"cnrm.cloud.google.com/project-id": "my-project"})
			}
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != "unknown" {
				t.Errorf("CAISURL = %q, want %q", res.CAISURL, "unknown")
			}
			if !strings.Contains(res.Error, "invalid StorageBucket name") {
				t.Errorf("Error = %q, want substring %q", res.Error, "invalid StorageBucket name")
			}
			if strings.Contains(res.Error, "cannot resolve project") {
				t.Errorf("Error = %q, must not fall through to 'cannot resolve project'", res.Error)
			}
		})
	}
}

func TestMapper_ProjectNumberKeyedKinds_NumericStaticKRMFakeAndUnresolvable(t *testing.T) {
	ctx := context.Background()

	type kindCase struct {
		name         string
		yamlTemplate string
		wantURL      string
	}
	kindCases := []kindCase{
		{
			name: "Service",
			yamlTemplate: `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: %q
spec: {}
`,
			wantURL: "//serviceusage.googleapis.com/projects/123456789012/services/secretmanager.googleapis.com",
		},
		{
			name: "MonitoringDashboard",
			yamlTemplate: `
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringDashboard
metadata:
  name: my-dashboard
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: %q
spec:
  displayName: My Dashboard
`,
			wantURL: "//monitoring.googleapis.com/projects/123456789012/dashboards/my-dashboard",
		},
		{
			name: "LoggingLogMetric",
			yamlTemplate: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogMetric
metadata:
  name: my-metric
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: %q
spec:
  filter: "severity>=ERROR"
`,
			wantURL: "//logging.googleapis.com/projects/123456789012/metrics/my-metric",
		},
		{
			name: "LoggingLogSink project-scoped",
			yamlTemplate: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: my-sink
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: %q
spec:
  destination:
    storageBucketRef:
      external: my-dest-bucket
`,
			wantURL: "//logging.googleapis.com/projects/123456789012/sinks/my-sink",
		},
	}

	t.Run("numeric project ID passes through offline with zero resolver calls", func(t *testing.T) {
		fakeRes := &fakeProjectNumberResolver{numbers: map[string]string{}}
		mapper := NewMapper(WithProjectNumberResolver(fakeRes))

		for _, kc := range kindCases {
			u := mustParseSingleYAML(t, strings.ReplaceAll(kc.yamlTemplate, "%q", `"123456789012"`))
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != kc.wantURL || res.Error != "" {
				t.Errorf("%s: got (url=%q, err=%q), want (url=%q, err=%q)", kc.name, res.CAISURL, res.Error, kc.wantURL, "")
			}
		}
		if got := fakeRes.calls.Load(); got != 0 {
			t.Errorf("expected 0 resolver calls for numeric project IDs, got %d", got)
		}
	})

	t.Run("KRM Project auto-harvest via MapObjects and WithProjectObjects", func(t *testing.T) {
		projYAML := `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: proj-k8s-name
  namespace: default
spec:
  name: My Project
  resourceID: my-project
status:
  number: "projects/123456789012"
`
		projObj := mustParseSingleYAML(t, projYAML)
		fakeRes := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "999999999999"}}
		mapper := NewMapper(
			WithProjectObjects([]*unstructured.Unstructured{projObj}),
			WithProjectNumberResolver(fakeRes),
		)

		for _, kc := range kindCases {
			u := mustParseSingleYAML(t, strings.ReplaceAll(kc.yamlTemplate, "%q", `"my-project"`))
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != kc.wantURL || res.Error != "" {
				t.Errorf("%s: got (url=%q, err=%q), want (url=%q, err=%q)", kc.name, res.CAISURL, res.Error, kc.wantURL, "")
			}
		}
		if got := fakeRes.calls.Load(); got != 0 {
			t.Errorf("expected KRM Project harvest to avoid calling external resolver, got %d calls", got)
		}
	})

	t.Run("KRM Project resolved via spec.projectRef.name and lazy reader.List", func(t *testing.T) {
		projByName := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: my-project
  namespace: default
spec:
  name: My Project
status:
  number: "123456789012"
`)
		svcWithRef := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: default
spec:
  projectRef:
    name: my-project
`)
		svcWithAnnotation := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: pubsub.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`)
		reader := NewInMemoryReader(NewScheme(), []*unstructured.Unstructured{projByName, svcWithRef, svcWithAnnotation})

		// Targeted reader.Get path (no WithProjectObjects).
		mapperGet := NewMapper(WithReader(reader))
		resRef := mapperGet.ResourceToCAISURL(ctx, svcWithRef)
		if want := "//serviceusage.googleapis.com/projects/123456789012/services/secretmanager.googleapis.com"; resRef.CAISURL != want || resRef.Error != "" {
			t.Errorf("projectRef.name resolution got (%q, %q), want (%q, %q)", resRef.CAISURL, resRef.Error, want, "")
		}

		// Lazy reader.List path (annotation only, no WithProjectObjects).
		mapperList := NewMapper(WithReader(reader))
		resAnn := mapperList.ResourceToCAISURL(ctx, svcWithAnnotation)
		if want := "//serviceusage.googleapis.com/projects/123456789012/services/pubsub.googleapis.com"; resAnn.CAISURL != want || resAnn.Error != "" {
			t.Errorf("lazy reader.List resolution got (%q, %q), want (%q, %q)", resAnn.CAISURL, resAnn.Error, want, "")
		}
	})

	t.Run("static map overrides KRM Project status.number", func(t *testing.T) {
		projObj := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: my-project
  namespace: default
spec:
  name: My Project
status:
  number: "111111111111"
`)
		staticRes, err := NewStaticProjectNumberResolver(map[string]string{"my-project": "123456789012"})
		if err != nil {
			t.Fatalf("NewStaticProjectNumberResolver failed: %v", err)
		}
		mapper := NewMapper(
			WithProjectObjects([]*unstructured.Unstructured{projObj}),
			WithProjectNumberResolver(staticRes),
		)

		u := mustParseSingleYAML(t, strings.ReplaceAll(kindCases[0].yamlTemplate, "%q", `"my-project"`))
		res := mapper.ResourceToCAISURL(ctx, u)
		if res.CAISURL != kindCases[0].wantURL || res.Error != "" {
			t.Errorf("static override got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, kindCases[0].wantURL, "")
		}
	})

	t.Run("fake resolver is cached across repeated lookups for same project ID", func(t *testing.T) {
		fakeRes := &fakeProjectNumberResolver{
			numbers: map[string]string{"my-project": "123456789012"},
		}
		mapper := NewMapper(WithProjectNumberResolver(fakeRes))

		for _, kc := range kindCases {
			u := mustParseSingleYAML(t, strings.ReplaceAll(kc.yamlTemplate, "%q", `"my-project"`))
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != kc.wantURL || res.Error != "" {
				t.Errorf("%s: got (url=%q, err=%q), want (url=%q, err=%q)", kc.name, res.CAISURL, res.Error, kc.wantURL, "")
			}
		}
		if got := fakeRes.calls.Load(); got != 1 {
			t.Errorf("expected exactly 1 resolver call due to caching, got %d", got)
		}
	})

	t.Run("fake resolver error is surfaced and returns unknown", func(t *testing.T) {
		fakeRes := &fakeProjectNumberResolver{err: errors.New("permission denied")}
		mapper := NewMapper(WithProjectNumberResolver(fakeRes))

		u := mustParseSingleYAML(t, strings.ReplaceAll(kindCases[0].yamlTemplate, "%q", `"my-project"`))
		res := mapper.ResourceToCAISURL(ctx, u)
		if res.CAISURL != "unknown" {
			t.Errorf("CAISURL = %q, want %q", res.CAISURL, "unknown")
		}
		if !strings.Contains(res.Error, "permission denied") {
			t.Errorf("Error = %q, want substring %q", res.Error, "permission denied")
		}
	})

	t.Run("unresolvable string and non-canonical project IDs fail cleanly offline", func(t *testing.T) {
		mapper := NewMapper()
		badProjectIDs := []string{"my-project", "012345", "123-abc", "my-proj-123"}

		for _, projectID := range badProjectIDs {
			for _, kc := range kindCases {
				u := mustParseSingleYAML(t, strings.ReplaceAll(kc.yamlTemplate, "%q", `"`+projectID+`"`))
				res := mapper.ResourceToCAISURL(ctx, u)
				if res.CAISURL != "unknown" {
					t.Errorf("%s (project=%q): CAISURL = %q, want %q", kc.name, projectID, res.CAISURL, "unknown")
				}
				if !strings.Contains(res.Error, projectID) || !strings.Contains(res.Error, "--project-number") {
					t.Errorf("%s (project=%q): Error = %q, want actionable message naming project ID and --project-number", kc.name, projectID, res.Error)
				}
			}
		}
	})
}

func TestMapper_LoggingLogSink_AllParentScopes(t *testing.T) {
	ctx := context.Background()
	fakeRes := &fakeProjectNumberResolver{numbers: map[string]string{}}
	mapper := NewMapper(WithProjectNumberResolver(fakeRes))

	tests := []struct {
		name    string
		yaml    string
		wantURL string
	}{
		{
			name: "folder scope bare numeric ID",
			yaml: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: folder-sink
  namespace: default
spec:
  folderRef:
    external: "123451001"
  destination:
    storageBucketRef:
      external: my-bucket
`,
			wantURL: "//logging.googleapis.com/folders/123451001/sinks/folder-sink",
		},
		{
			name: "folder scope prefixed",
			yaml: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: folder-sink-prefixed
  namespace: default
spec:
  folderRef:
    external: "folders/123451001"
  destination:
    storageBucketRef:
      external: my-bucket
`,
			wantURL: "//logging.googleapis.com/folders/123451001/sinks/folder-sink-prefixed",
		},
		{
			name: "organization scope bare numeric ID",
			yaml: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: org-sink
  namespace: default
spec:
  organizationRef:
    external: "123450001"
  destination:
    storageBucketRef:
      external: my-bucket
`,
			wantURL: "//logging.googleapis.com/organizations/123450001/sinks/org-sink",
		},
		{
			name: "organization scope prefixed",
			yaml: `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: org-sink-prefixed
  namespace: default
spec:
  organizationRef:
    external: "organizations/123450001"
  destination:
    storageBucketRef:
      external: my-bucket
`,
			wantURL: "//logging.googleapis.com/organizations/123450001/sinks/org-sink-prefixed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL || res.Error != "" {
				t.Errorf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, tc.wantURL, "")
			}
		})
	}

	// BillingAccount parent scope (supported by LoggingLogSinkIdentity) preserves billingAccounts/ verbatim.
	billingID := &loggingv1beta1.LoggingLogSinkIdentity{
		BillingAccount: "019043-FC3F99-9C221B",
		Sink:           "billing-sink",
	}
	billingURL, err := mapper.formatCAIURLFromIdentity(
		ctx,
		schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogSink"},
		nil,
		billingID,
	)
	if err != nil {
		t.Fatalf("formatCAIURLFromIdentity(billingAccount) unexpected error: %v", err)
	}
	if want := "//logging.googleapis.com/billingAccounts/019043-FC3F99-9C221B/sinks/billing-sink"; billingURL != want {
		t.Errorf("billingAccount URL = %q, want %q", billingURL, want)
	}

	if got := fakeRes.calls.Load(); got != 0 {
		t.Errorf("expected 0 project-number resolver calls for non-project LoggingLogSink scopes, got %d", got)
	}

	// Ambiguous multiple parent refs return error.
	ambiguous := mustParseSingleYAML(t, `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: bad-sink
  namespace: default
spec:
  projectRef:
    external: my-project
  folderRef:
    external: "123451001"
  destination:
    storageBucketRef:
      external: my-bucket
`)
	ambRes := mapper.ResourceToCAISURL(ctx, ambiguous)
	if ambRes.CAISURL != "unknown" || ambRes.Error == "" {
		t.Errorf("ambiguous LoggingLogSink got (%q, %q), want unknown + error", ambRes.CAISURL, ambRes.Error)
	}
}

func TestMapper_PubSubSchema(t *testing.T) {
	ctx := context.Background()

	baseYAML := `
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubSchema
metadata:
  name: my-schema
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  type: AVRO
  definition: '{"type":"string"}'
`

	t.Run("offline without revision emits unknown with actionable error", func(t *testing.T) {
		mapper := NewMapper()
		u := mustParseSingleYAML(t, baseYAML)
		res := mapper.ResourceToCAISURL(ctx, u)
		if res.CAISURL != "unknown" {
			t.Errorf("CAISURL = %q, want %q", res.CAISURL, "unknown")
		}
		if !strings.Contains(res.Error, "@<revision>") || !strings.Contains(res.Error, "--resolve-gcp") {
			t.Errorf("Error = %q, want explanation mentioning @<revision> and --resolve-gcp", res.Error)
		}
	})

	t.Run("explicit @revision in spec.resourceID emits exact CAI URL with project ID", func(t *testing.T) {
		mapper := NewMapper()
		u := mustParseSingleYAML(t, `
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubSchema
metadata:
  name: k8s-schema
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  resourceID: my-schema@abc123ef
  type: AVRO
`)
		res := mapper.ResourceToCAISURL(ctx, u)
		if want := "//pubsub.googleapis.com/projects/my-project/schemas/my-schema@abc123ef"; res.CAISURL != want || res.Error != "" {
			t.Errorf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, want, "")
		}
	})

	t.Run("defensive status revision fields are honored", func(t *testing.T) {
		statusPaths := [][]string{
			{"status", "observedState", "revisionId"},
			{"status", "observedState", "revisionID"},
			{"status", "revisionId"},
			{"status", "revisionID"},
		}
		mapper := NewMapper()
		for _, path := range statusPaths {
			u := mustParseSingleYAML(t, baseYAML)
			if err := unstructured.SetNestedField(u.Object, "rev9876", path...); err != nil {
				t.Fatalf("SetNestedField(%v) failed: %v", path, err)
			}
			res := mapper.ResourceToCAISURL(ctx, u)
			if want := "//pubsub.googleapis.com/projects/my-project/schemas/my-schema@rev9876"; res.CAISURL != want || res.Error != "" {
				t.Errorf("path %v: got (%q, %q), want (%q, %q)", path, res.CAISURL, res.Error, want, "")
			}
		}
	})

	t.Run("fake SchemaRevisionResolver preserves string project ID and caches", func(t *testing.T) {
		projRes := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "123456789012"}}
		schemaRes := &fakeSchemaRevisionResolver{revisions: map[string]string{"my-project/my-schema": "abc123ef"}}
		mapper := NewMapper(
			WithProjectNumberResolver(projRes),
			WithSchemaRevisionResolver(schemaRes),
		)

		u := mustParseSingleYAML(t, baseYAML)
		for i := 0; i < 2; i++ {
			res := mapper.ResourceToCAISURL(ctx, u)
			want := "//pubsub.googleapis.com/projects/my-project/schemas/my-schema@abc123ef"
			if res.CAISURL != want || res.Error != "" {
				t.Errorf("call %d: got (%q, %q), want (%q, %q)", i+1, res.CAISURL, res.Error, want, "")
			}
		}
		if got := projRes.calls.Load(); got != 0 {
			t.Errorf("expected 0 project-number calls for PubSubSchema, got %d", got)
		}
		if got := schemaRes.calls.Load(); got != 1 {
			t.Errorf("expected 1 cached schema-revision call, got %d", got)
		}
	})

	t.Run("fake SchemaRevisionResolver error is surfaced", func(t *testing.T) {
		schemaRes := &fakeSchemaRevisionResolver{err: errors.New("not found")}
		mapper := NewMapper(WithSchemaRevisionResolver(schemaRes))
		u := mustParseSingleYAML(t, baseYAML)
		res := mapper.ResourceToCAISURL(ctx, u)
		if res.CAISURL != "unknown" || !strings.Contains(res.Error, "not found") {
			t.Errorf("got (%q, %q), want unknown + 'not found'", res.CAISURL, res.Error)
		}
	})

	t.Run("valid PubSubSchema characters with explicit revision", func(t *testing.T) {
		mapper := NewMapper()
		u := mustParseSingleYAML(t, baseYAML)
		if err := unstructured.SetNestedField(u.Object, "MySchema_v1.2~beta+1%20@abc123ef", "spec", "resourceID"); err != nil {
			t.Fatalf("SetNestedField failed: %v", err)
		}
		res := mapper.ResourceToCAISURL(ctx, u)
		want := "//pubsub.googleapis.com/projects/my-project/schemas/MySchema_v1.2~beta+1%20@abc123ef"
		if res.CAISURL != want || res.Error != "" {
			t.Errorf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, want, "")
		}
	})

	t.Run("malformed @ revision suffixes fail without falling through to status or online resolver", func(t *testing.T) {
		cases := []struct {
			resourceID    string
			wantErrSubstr string
		}{
			{resourceID: "my-schema@", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@ ", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "@abc123ef", wantErrSubstr: "invalid PubSubSchema name"},
			{resourceID: "@", wantErrSubstr: "invalid PubSubSchema name"},
			{resourceID: "my-schema@a@b", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@rev 1", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@rev\t1", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@rev/1", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@rev?a=1", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@rev#frag", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my-schema@..", wantErrSubstr: "invalid PubSubSchema revision suffix"},
			{resourceID: "my schema@abc123ef", wantErrSubstr: "invalid PubSubSchema name"},
		}

		for _, tc := range cases {
			schemaRes := &fakeSchemaRevisionResolver{revisions: map[string]string{"my-project/my-schema": "rev-online"}}
			mapper := NewMapper(WithSchemaRevisionResolver(schemaRes))
			u := mustParseSingleYAML(t, baseYAML)
			if err := unstructured.SetNestedField(u.Object, tc.resourceID, "spec", "resourceID"); err != nil {
				t.Fatalf("SetNestedField(resourceID=%q) failed: %v", tc.resourceID, err)
			}
			if err := unstructured.SetNestedField(u.Object, "rev999", "status", "observedState", "revisionId"); err != nil {
				t.Fatalf("SetNestedField(status) failed: %v", err)
			}
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != "unknown" {
				t.Errorf("resourceID=%q: CAISURL = %q, want %q (error=%q)", tc.resourceID, res.CAISURL, "unknown", res.Error)
			}
			if !strings.Contains(res.Error, tc.wantErrSubstr) {
				t.Errorf("resourceID=%q: Error = %q, want substring %q", tc.resourceID, res.Error, tc.wantErrSubstr)
			}
			if got := schemaRes.calls.Load(); got != 0 {
				t.Errorf("resourceID=%q: expected 0 online resolver calls, got %d", tc.resourceID, got)
			}
		}

		// Offline trailing-@ (no status, no resolver) must return invalid-suffix error, not generic offline message.
		u := mustParseSingleYAML(t, baseYAML)
		if err := unstructured.SetNestedField(u.Object, "my-schema@", "spec", "resourceID"); err != nil {
			t.Fatalf("SetNestedField failed: %v", err)
		}
		offlineRes := NewMapper().ResourceToCAISURL(ctx, u)
		if offlineRes.CAISURL != "unknown" || !strings.Contains(offlineRes.Error, "invalid PubSubSchema revision suffix") || strings.Contains(offlineRes.Error, "unavailable in offline") {
			t.Errorf("offline trailing-@ got (%q, %q), want invalid revision suffix error without 'unavailable in offline'", offlineRes.CAISURL, offlineRes.Error)
		}
	})

	t.Run("invalid base schema name without @ fails before status or online resolver", func(t *testing.T) {
		badNames := []string{"my schema", "bad/schema", "my?schema", "my#schema", "my\tschema", ".."}
		for _, badName := range badNames {
			schemaRes := &fakeSchemaRevisionResolver{revisions: map[string]string{"my-project/" + badName: "rev-online"}}
			mapper := NewMapper(WithSchemaRevisionResolver(schemaRes))
			u := mustParseSingleYAML(t, baseYAML)
			if err := unstructured.SetNestedField(u.Object, badName, "spec", "resourceID"); err != nil {
				t.Fatalf("SetNestedField(%q) failed: %v", badName, err)
			}
			if err := unstructured.SetNestedField(u.Object, "rev999", "status", "observedState", "revisionId"); err != nil {
				t.Fatalf("SetNestedField(status) failed: %v", err)
			}
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != "unknown" || !strings.Contains(res.Error, "invalid PubSubSchema name") {
				t.Errorf("badName=%q: got (%q, %q), want unknown + 'invalid PubSubSchema name'", badName, res.CAISURL, res.Error)
			}
			if got := schemaRes.calls.Load(); got != 0 {
				t.Errorf("badName=%q: expected 0 online resolver calls, got %d", badName, got)
			}
		}
	})

	t.Run("invalid status revision IDs are rejected without calling online resolver", func(t *testing.T) {
		badStatusRevs := []string{"bad/rev", "rev@2", "rev/bad@weird", "rev 1", " rev1 ", "   ", "rev\t1", "rev?x=1", "rev#frag", "..", "rev\x001"}
		for _, badRev := range badStatusRevs {
			schemaRes := &fakeSchemaRevisionResolver{revisions: map[string]string{"my-project/my-schema": "rev-online"}}
			mapper := NewMapper(WithSchemaRevisionResolver(schemaRes))
			u := mustParseSingleYAML(t, baseYAML)
			if err := unstructured.SetNestedField(u.Object, badRev, "status", "observedState", "revisionId"); err != nil {
				t.Fatalf("SetNestedField(%q) failed: %v", badRev, err)
			}
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != "unknown" || !strings.Contains(res.Error, "invalid PubSubSchema status revision ID") {
				t.Errorf("badRev=%q: got (%q, %q), want unknown + 'invalid PubSubSchema status revision ID'", badRev, res.CAISURL, res.Error)
			}
			if got := schemaRes.calls.Load(); got != 0 {
				t.Errorf("badRev=%q: expected 0 online resolver calls, got %d", badRev, got)
			}
		}
	})

	t.Run("invalid resolved revision ID from SchemaRevisionResolver is rejected and never cached", func(t *testing.T) {
		seq := &sequentialSchemaRevisionResolver{
			responses: []string{"bad/rev@inject", "rev 1", "abc123ef"},
		}
		mapper := NewMapper(WithSchemaRevisionResolver(seq))
		u := mustParseSingleYAML(t, baseYAML)

		for call := 1; call <= 2; call++ {
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != "unknown" || !strings.Contains(res.Error, "invalid PubSubSchema revision ID") {
				t.Errorf("call %d: got (%q, %q), want unknown + 'invalid PubSubSchema revision ID'", call, res.CAISURL, res.Error)
			}
		}
		if got := seq.calls.Load(); got != 2 {
			t.Fatalf("after 2 invalid responses, expected 2 calls, got %d", got)
		}

		res3 := mapper.ResourceToCAISURL(ctx, u)
		want := "//pubsub.googleapis.com/projects/my-project/schemas/my-schema@abc123ef"
		if res3.CAISURL != want || res3.Error != "" {
			t.Fatalf("call 3: got (%q, %q), want (%q, %q)", res3.CAISURL, res3.Error, want, "")
		}
		if got := seq.calls.Load(); got != 3 {
			t.Fatalf("after call 3, expected 3 calls, got %d", got)
		}

		res4 := mapper.ResourceToCAISURL(ctx, u)
		if res4.CAISURL != want || res4.Error != "" {
			t.Fatalf("call 4 (cached): got (%q, %q), want (%q, %q)", res4.CAISURL, res4.Error, want, "")
		}
		if got := seq.calls.Load(); got != 3 {
			t.Errorf("call 4 should hit cache: expected 3 calls, got %d", got)
		}
	})
}

type sequentialSchemaRevisionResolver struct {
	responses []string
	calls     atomic.Int32
}

func (s *sequentialSchemaRevisionResolver) ResolveSchemaRevision(_ context.Context, _, _ string) (string, error) {
	idx := int(s.calls.Add(1)) - 1
	if idx < len(s.responses) {
		return s.responses[idx], nil
	}
	return "", nil
}

func TestMapper_NonCAIKindsAndLegacyUnsupportedKinds(t *testing.T) {
	ctx := context.Background()
	mapper := NewMapper()

	nonCAICases := []struct {
		apiVersion string
		kind       string
	}{
		// Confirmed GH #11550 non-CAI kinds
		{"bigtable.cnrm.cloud.google.com/v1beta1", "BigtableGCPolicy"},
		{"logging.cnrm.cloud.google.com/v1beta1", "LoggingLogExclusion"},
		{"serviceusage.cnrm.cloud.google.com/v1beta1", "ServiceIdentity"},
		// Non-CAI kinds previously in unsupportedKinds
		{"bigqueryconnection.cnrm.cloud.google.com/v1alpha1", "BigQueryConnectionConnection"},
		{"firestore.cnrm.cloud.google.com/v1alpha1", "FirestoreBackupSchedule"},
		{"firestore.cnrm.cloud.google.com/v1beta1", "FirestoreIndex"},
		{"workflowexecutions.cnrm.cloud.google.com/v1alpha1", "WorkflowsExecution"},
		// Confirmed non-CAI structural sub-resources
		{"bigquery.cnrm.cloud.google.com/v1alpha1", "BigQueryDatasetAccess"},
		{"alloydb.cnrm.cloud.google.com/v1beta1", "AlloyDBUser"},
		{"compute.cnrm.cloud.google.com/v1beta1", "ComputeRouterInterface"},
		{"compute.cnrm.cloud.google.com/v1beta1", "ComputeRouterNAT"},
		{"logging.cnrm.cloud.google.com/v1alpha1", "LoggingLogScope"},
		{"logging.cnrm.cloud.google.com/v1alpha1", "LoggingCMEKSetting"},
		{"resourcemanager.cnrm.cloud.google.com/v1alpha1", "ResourceManagerTagHold"},
		{"sql.cnrm.cloud.google.com/v1beta1", "SQLSSLCert"},
		{"billingbudgets.cnrm.cloud.google.com/v1alpha1", "BillingBudgetsBudget"},
	}

	for _, tc := range nonCAICases {
		u := &unstructured.Unstructured{}
		u.SetAPIVersion(tc.apiVersion)
		u.SetKind(tc.kind)
		u.SetName("test-obj")
		u.SetNamespace("default")
		u.SetAnnotations(map[string]string{"cnrm.cloud.google.com/project-id": "my-project"})

		res := mapper.ResourceToCAISURL(ctx, u)
		wantErr := tc.kind + " has no Cloud Asset Inventory asset type"
		if res.CAISURL != "unknown" || res.Error != wantErr {
			t.Errorf("%s: got (url=%q, err=%q), want (url=%q, err=%q)", tc.kind, res.CAISURL, res.Error, "unknown", wantErr)
		}
	}

	// Legacy unsupportedKinds that ARE in CAI stay "not yet supported".
	legacyUnsupported := []struct {
		apiVersion string
		kind       string
	}{
		{"resourcemanager.cnrm.cloud.google.com/v1beta1", "Folder"},
		{"container.cnrm.cloud.google.com/v1beta1", "ContainerCluster"},
		{"monitoring.cnrm.cloud.google.com/v1beta1", "MonitoringNotificationChannel"},
		{"monitoring.cnrm.cloud.google.com/v1beta1", "MonitoringUptimeCheckConfig"},
		{"vertexai.cnrm.cloud.google.com/v1beta1", "VertexAIDataset"},
		{"workstations.cnrm.cloud.google.com/v1beta1", "WorkstationConfig"},
		{"cloudbuild.cnrm.cloud.google.com/v1beta1", "CloudBuildWorkerPool"},
	}
	for _, tc := range legacyUnsupported {
		u := &unstructured.Unstructured{}
		u.SetAPIVersion(tc.apiVersion)
		u.SetKind(tc.kind)
		u.SetName("test-obj")
		u.SetNamespace("default")

		res := mapper.ResourceToCAISURL(ctx, u)
		if res.CAISURL != "unknown" || res.Error != "not yet supported" {
			t.Errorf("%s: got (url=%q, err=%q), want (url=%q, err=%q)", tc.kind, res.CAISURL, res.Error, "unknown", "not yet supported")
		}
	}
}

func TestMapper_PrivilegedAccessManagerEntitlement(t *testing.T) {
	ctx := context.Background()
	mapper := NewMapper()

	tests := []struct {
		name    string
		yaml    string
		wantURL string
	}{
		{
			name: "project scope",
			yaml: `
apiVersion: privilegedaccessmanager.cnrm.cloud.google.com/v1beta1
kind: PrivilegedAccessManagerEntitlement
metadata:
  name: my-entitlement
  namespace: default
spec:
  projectRef:
    external: my-project
  location: global
`,
			wantURL: "//privilegedaccessmanager.googleapis.com/projects/my-project/locations/global/entitlements/my-entitlement",
		},
		{
			name: "folder scope",
			yaml: `
apiVersion: privilegedaccessmanager.cnrm.cloud.google.com/v1beta1
kind: PrivilegedAccessManagerEntitlement
metadata:
  name: folder-entitlement
  namespace: default
spec:
  folderRef:
    external: folders/123451001
  location: global
`,
			wantURL: "//privilegedaccessmanager.googleapis.com/folders/123451001/locations/global/entitlements/folder-entitlement",
		},
		{
			name: "organization scope",
			yaml: `
apiVersion: privilegedaccessmanager.cnrm.cloud.google.com/v1beta1
kind: PrivilegedAccessManagerEntitlement
metadata:
  name: org-entitlement
  namespace: default
spec:
  organizationRef:
    external: organizations/123450001
  location: global
`,
			wantURL: "//privilegedaccessmanager.googleapis.com/organizations/123450001/locations/global/entitlements/org-entitlement",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL || res.Error != "" {
				t.Errorf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, tc.wantURL, "")
			}
		})
	}
}

func TestMapper_SiblingProjectNumberKinds(t *testing.T) {
	ctx := context.Background()

	t.Run("Project harvests own status.number", func(t *testing.T) {
		projWithStatus := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: k8s-proj
  namespace: default
spec:
  name: My Project
  resourceID: my-project
status:
  number: "123456789012"
`)
		mapper := NewMapper()
		res := mapper.ResourceToCAISURL(ctx, projWithStatus)
		if want := "//cloudresourcemanager.googleapis.com/projects/123456789012"; res.CAISURL != want || res.Error != "" {
			t.Errorf("Project with status.number got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, want, "")
		}

		projWithoutStatus := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: unmapped-project
  namespace: default
spec:
  name: Unmapped Project
`)
		res2 := mapper.ResourceToCAISURL(ctx, projWithoutStatus)
		if res2.CAISURL != "unknown" || res2.Error == "" {
			t.Errorf("Project without status.number got (%q, %q), want unknown + error", res2.CAISURL, res2.Error)
		}
	})

	t.Run("LoggingLogBucket project vs folder/org scopes", func(t *testing.T) {
		staticRes, err := NewStaticProjectNumberResolver(map[string]string{"my-project": "123456789012"})
		if err != nil {
			t.Fatalf("NewStaticProjectNumberResolver failed: %v", err)
		}
		mapper := NewMapper(WithProjectNumberResolver(staticRes))

		projBucket := mustParseSingleYAML(t, `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogBucket
metadata:
  name: my-log-bucket
  namespace: default
spec:
  projectRef:
    external: my-project
  location: global
`)
		resProj := mapper.ResourceToCAISURL(ctx, projBucket)
		if want := "//logging.googleapis.com/projects/123456789012/locations/global/buckets/my-log-bucket"; resProj.CAISURL != want || resProj.Error != "" {
			t.Errorf("project LoggingLogBucket got (%q, %q), want (%q, %q)", resProj.CAISURL, resProj.Error, want, "")
		}

		folderBucket := mustParseSingleYAML(t, `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogBucket
metadata:
  name: folder-log-bucket
  namespace: default
spec:
  folderRef:
    external: folders/123451001
  location: global
`)
		resFolder := NewMapper().ResourceToCAISURL(ctx, folderBucket)
		if want := "//logging.googleapis.com/folders/123451001/locations/global/buckets/folder-log-bucket"; resFolder.CAISURL != want || resFolder.Error != "" {
			t.Errorf("folder LoggingLogBucket got (%q, %q), want (%q, %q)", resFolder.CAISURL, resFolder.Error, want, "")
		}
	})

	t.Run("MonitoringAlertPolicy, ArtifactRegistryRule, BigQueryReservationCapacityCommitment, ServiceDirectoryNamespace", func(t *testing.T) {
		staticRes, err := NewStaticProjectNumberResolver(map[string]string{"my-project": "123456789012"})
		if err != nil {
			t.Fatalf("NewStaticProjectNumberResolver failed: %v", err)
		}
		mapper := NewMapper(WithProjectNumberResolver(staticRes))

		cases := []struct {
			name    string
			yaml    string
			wantURL string
		}{
			{
				name: "MonitoringAlertPolicy",
				yaml: `
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringAlertPolicy
metadata:
  name: my-policy
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  displayName: My Policy
status:
  name: projects/my-project/alertPolicies/99887766
`,
				wantURL: "//monitoring.googleapis.com/projects/123456789012/alertPolicies/99887766",
			},
			{
				name: "ArtifactRegistryRule",
				yaml: `
apiVersion: artifactregistry.cnrm.cloud.google.com/v1alpha1
kind: ArtifactRegistryRule
metadata:
  name: my-rule
  namespace: default
spec:
  parentRef:
    external: projects/my-project/locations/us-central1/repositories/my-repo
`,
				wantURL: "//artifactregistry.googleapis.com/projects/123456789012/locations/us-central1/repositories/my-repo/rules/my-rule",
			},
			{
				name: "BigQueryReservationCapacityCommitment",
				yaml: `
apiVersion: bigqueryreservation.cnrm.cloud.google.com/v1alpha1
kind: BigQueryReservationCapacityCommitment
metadata:
  name: my-commitment
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  location: us-central1
`,
				wantURL: "//bigqueryreservation.googleapis.com/projects/123456789012/locations/us-central1/capacityCommitments/my-commitment",
			},
			{
				name: "ServiceDirectoryNamespace",
				yaml: `
apiVersion: servicedirectory.cnrm.cloud.google.com/v1beta1
kind: ServiceDirectoryNamespace
metadata:
  name: my-sd-ns
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  location: us-central1
`,
				wantURL: "//servicedirectory.googleapis.com/projects/123456789012/locations/us-central1/namespaces/my-sd-ns",
			},
		}

		for _, tc := range cases {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL || res.Error != "" {
				t.Errorf("%s: got (%q, %q), want (%q, %q)", tc.name, res.CAISURL, res.Error, tc.wantURL, "")
			}

			// Verify unresolvable offline fails cleanly instead of emitting project ID.
			offlineRes := NewMapper().ResourceToCAISURL(ctx, u)
			if offlineRes.CAISURL != "unknown" || offlineRes.Error == "" {
				t.Errorf("%s offline: got (%q, %q), want unknown + error", tc.name, offlineRes.CAISURL, offlineRes.Error)
			}
		}
	})
}

func TestMapper_UnaffectedProjectIDKinds(t *testing.T) {
	ctx := context.Background()
	fakeRes := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "123456789012"}}
	mapper := NewMapper(WithProjectNumberResolver(fakeRes))

	cases := []struct {
		name    string
		yaml    string
		wantURL string
	}{
		{
			name: "PubSubTopic",
			yaml: `
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: my-topic
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`,
			wantURL: "//pubsub.googleapis.com/projects/my-project/topics/my-topic",
		},
		{
			name: "PubSubSubscription",
			yaml: `
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubSubscription
metadata:
  name: my-sub
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  topicRef:
    external: projects/my-project/topics/my-topic
`,
			wantURL: "//pubsub.googleapis.com/projects/my-project/subscriptions/my-sub",
		},
		{
			name: "BigQueryDataset",
			yaml: `
apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: my-dataset
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`,
			wantURL: "//bigquery.googleapis.com/projects/my-project/datasets/my-dataset",
		},
		{
			name: "BigQueryTable",
			yaml: `
apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryTable
metadata:
  name: my-table
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  datasetRef:
    external: projects/my-project/datasets/my-dataset
`,
			wantURL: "//bigquery.googleapis.com/projects/my-project/datasets/my-dataset/tables/my-table",
		},
		{
			name: "SpannerInstance",
			yaml: `
apiVersion: spanner.cnrm.cloud.google.com/v1beta1
kind: SpannerInstance
metadata:
  name: my-spanner
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  config: regional-us-central1
  displayName: My Spanner
`,
			wantURL: "//spanner.googleapis.com/projects/my-project/instances/my-spanner",
		},
		{
			name: "BigtableAppProfile",
			yaml: `
apiVersion: bigtable.cnrm.cloud.google.com/v1beta1
kind: BigtableAppProfile
metadata:
  name: my-profile
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  instanceRef:
    external: projects/my-project/instances/my-instance
`,
			wantURL: "//bigtable.googleapis.com/projects/my-project/instances/my-instance/appProfiles/my-profile",
		},
		{
			name: "KMSKeyRing",
			yaml: `
apiVersion: kms.cnrm.cloud.google.com/v1beta1
kind: KMSKeyRing
metadata:
  name: my-keyring
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  location: global
`,
			wantURL: "//cloudkms.googleapis.com/projects/my-project/locations/global/keyRings/my-keyring",
		},
		{
			name: "KMSCryptoKey",
			yaml: `
apiVersion: kms.cnrm.cloud.google.com/v1beta1
kind: KMSCryptoKey
metadata:
  name: my-key
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  keyRingRef:
    external: projects/my-project/locations/global/keyRings/my-keyring
`,
			wantURL: "//cloudkms.googleapis.com/projects/my-project/locations/global/keyRings/my-keyring/cryptoKeys/my-key",
		},
		{
			name: "ArtifactRegistryRepository",
			yaml: `
apiVersion: artifactregistry.cnrm.cloud.google.com/v1beta1
kind: ArtifactRegistryRepository
metadata:
  name: my-repo
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  location: us-central1
  format: DOCKER
`,
			wantURL: "//artifactregistry.googleapis.com/projects/my-project/locations/us-central1/repositories/my-repo",
		},
		{
			name: "ComputeNetwork",
			yaml: `
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeNetwork
metadata:
  name: my-vpc
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`,
			wantURL: "//compute.googleapis.com/projects/my-project/global/networks/my-vpc",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL || res.Error != "" {
				t.Errorf("%s: got (%q, %q), want (%q, %q)", tc.name, res.CAISURL, res.Error, tc.wantURL, "")
			}
		})
	}

	if got := fakeRes.calls.Load(); got != 0 {
		t.Errorf("expected 0 project-number resolver calls for project-ID-keyed kinds, got %d", got)
	}
}

func TestInMemoryReader_List(t *testing.T) {
	ctx := context.Background()
	objs := mustParseYAMLObjects(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: proj-a
  namespace: ns-a
spec:
  name: Project A
status:
  number: "111111111111"
---
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: proj-b
  namespace: ns-b
spec:
  name: Project B
status:
  number: "222222222222"
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: bucket-a
  namespace: ns-a
spec: {}
`)

	reader := NewInMemoryReader(NewScheme(), append(objs, nil))

	// List all Projects across all namespaces.
	allProjects := &unstructured.UnstructuredList{}
	allProjects.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "resourcemanager.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ProjectList",
	})
	if err := reader.List(ctx, allProjects); err != nil {
		t.Fatalf("List(ProjectList) failed: %v", err)
	}
	if len(allProjects.Items) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(allProjects.Items))
	}

	// List Projects filtered by namespace.
	nsProjects := &unstructured.UnstructuredList{}
	nsProjects.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "resourcemanager.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ProjectList",
	})
	if err := reader.List(ctx, nsProjects, client.InNamespace("ns-b")); err != nil {
		t.Fatalf("List(ProjectList, ns-b) failed: %v", err)
	}
	if len(nsProjects.Items) != 1 || nsProjects.Items[0].GetName() != "proj-b" {
		t.Fatalf("expected [proj-b], got %v", nsProjects.Items)
	}

	// Empty list when kind does not match.
	emptyList := &unstructured.UnstructuredList{}
	emptyList.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "pubsub.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "PubSubTopicList",
	})
	if err := reader.List(ctx, emptyList); err != nil {
		t.Fatalf("List(PubSubTopicList) failed: %v", err)
	}
	if len(emptyList.Items) != 0 {
		t.Fatalf("expected 0 topics, got %d", len(emptyList.Items))
	}

	// Typed-nil, untyped-nil, and non-UnstructuredList return errors cleanly without panicking.
	var typedNilList *unstructured.UnstructuredList
	if err := reader.List(ctx, typedNilList); err == nil {
		t.Errorf("List(typed-nil *unstructured.UnstructuredList) expected error, got nil")
	}
	if err := reader.List(ctx, nil); err == nil {
		t.Errorf("List(nil) expected error, got nil")
	}
	if err := reader.List(ctx, &unsupportedObjectList{}); err == nil {
		t.Errorf("List(non-UnstructuredList) expected error, got nil")
	}

	// Deep-copy mutation isolation: mutating returned items must not affect reader state or original objs.
	allProjects.Items[0].SetName("mutated")
	if err := unstructured.SetNestedField(allProjects.Items[0].Object, "999999999999", "status", "number"); err != nil {
		t.Fatalf("SetNestedField failed: %v", err)
	}
	if objs[0].GetName() != "proj-a" {
		t.Errorf("original objs[0].Name mutated to %q, want %q", objs[0].GetName(), "proj-a")
	}
	reListed := &unstructured.UnstructuredList{}
	reListed.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "resourcemanager.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ProjectList",
	})
	if err := reader.List(ctx, reListed); err != nil {
		t.Fatalf("re-List(ProjectList) failed: %v", err)
	}
	if len(reListed.Items) != 2 || reListed.Items[0].GetName() != "proj-a" {
		t.Fatalf("re-listed items[0].Name = %q, want %q", reListed.Items[0].GetName(), "proj-a")
	}
	gotNum, _, err := unstructured.NestedString(reListed.Items[0].Object, "status", "number")
	if err != nil || gotNum != "111111111111" {
		t.Errorf("re-listed items[0].status.number = (%q, %v), want (%q, nil)", gotNum, err, "111111111111")
	}
}

type unsupportedObjectList struct {
	client.ObjectList
}

func TestLegacyGetCAISIdentitiesPreserved(t *testing.T) {
	ctx := context.Background()
	objs := mustParseYAMLObjects(t, `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: my-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogExclusion
metadata:
  name: my-exclusion
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  filter: "severity=DEBUG"
---
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`)

	scheme := NewScheme()
	reader := NewInMemoryReader(scheme, objs)
	results, err := GetCAISIdentities(ctx, scheme, reader, objs)
	if err != nil {
		t.Fatalf("GetCAISIdentities failed: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	wantURLs := []string{
		"//storage.googleapis.com/projects/my-project/buckets/my-bucket",
		"//logging.googleapis.com/projects/my-project/exclusions/my-exclusion",
		"//serviceusage.googleapis.com/projects/my-project/services/secretmanager.googleapis.com",
	}
	for i, want := range wantURLs {
		if results[i].CAISURL != want || results[i].Error != "" {
			t.Errorf("result[%d] (%s) = (%q, %q), want (%q, %q)", i, results[i].Kind, results[i].CAISURL, results[i].Error, want, "")
		}
	}
}

func TestCRMProjectNumberResolver_WithHTTPTestServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v3/projects/my-project" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/123456789012","projectId":"my-project"}`))
	}))
	defer srv.Close()

	ctx := context.Background()
	resolver, err := NewCRMProjectNumberResolver(
		ctx,
		"",
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewCRMProjectNumberResolver failed: %v", err)
	}
	defer func() {
		if err := resolver.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	}()

	for i := 0; i < 2; i++ {
		got, err := resolver.ResolveProjectNumber(ctx, "my-project")
		if err != nil {
			t.Fatalf("ResolveProjectNumber call %d failed: %v", i+1, err)
		}
		if got != "123456789012" {
			t.Errorf("ResolveProjectNumber call %d = %q, want %q", i+1, got, "123456789012")
		}
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("expected 1 cached HTTP call to CRM REST server, got %d", got)
	}
}

func TestPubSubSchemaRevisionResolver_WithHTTPTestServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/projects/my-project/schemas/my-schema" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/my-project/schemas/my-schema","revisionId":"abc123ef"}`))
	}))
	defer srv.Close()

	ctx := context.Background()
	resolver, err := NewPubSubSchemaRevisionResolver(
		ctx,
		"",
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewPubSubSchemaRevisionResolver failed: %v", err)
	}
	defer func() {
		if err := resolver.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	}()

	for i := 0; i < 2; i++ {
		got, err := resolver.ResolveSchemaRevision(ctx, "my-project", "my-schema")
		if err != nil {
			t.Fatalf("ResolveSchemaRevision call %d failed: %v", i+1, err)
		}
		if got != "abc123ef" {
			t.Errorf("ResolveSchemaRevision call %d = %q, want %q", i+1, got, "abc123ef")
		}
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("expected 1 cached HTTP call to Pub/Sub REST server, got %d", got)
	}
}

func TestPubSubSchemaRevisionResolver_RejectsInvalidRevisionAndDoesNotCache(t *testing.T) {
	revisions := []string{"bad/rev@inject", "rev 1", " rev1 ", "abc123ef"}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := int(hits.Add(1)) - 1
		if r.URL.Path != "/v1/projects/my-project/schemas/my-schema" {
			http.NotFound(w, r)
			return
		}
		rev := ""
		if idx < len(revisions) {
			rev = revisions[idx]
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"name":"projects/my-project/schemas/my-schema","revisionId":%q}`, rev)
	}))
	defer srv.Close()

	ctx := context.Background()
	resolver, err := NewPubSubSchemaRevisionResolver(
		ctx,
		"",
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewPubSubSchemaRevisionResolver failed: %v", err)
	}
	defer func() {
		if err := resolver.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	}()

	for i := 1; i <= 3; i++ {
		got, err := resolver.ResolveSchemaRevision(ctx, "my-project", "my-schema")
		if err == nil || !strings.Contains(err.Error(), "invalid revision ID") {
			t.Fatalf("call %d: got (%q, %v), want error containing 'invalid revision ID'", i, got, err)
		}
		if gotHits := hits.Load(); gotHits != int32(i) {
			t.Fatalf("call %d: hits = %d, want %d (invalid revision must not be cached)", i, gotHits, i)
		}
	}

	got4, err := resolver.ResolveSchemaRevision(ctx, "my-project", "my-schema")
	if err != nil || got4 != "abc123ef" {
		t.Fatalf("call 4: got (%q, %v), want (%q, nil)", got4, err, "abc123ef")
	}
	if gotHits := hits.Load(); gotHits != 4 {
		t.Fatalf("call 4: hits = %d, want 4", gotHits)
	}

	got5, err := resolver.ResolveSchemaRevision(ctx, "my-project", "my-schema")
	if err != nil || got5 != "abc123ef" {
		t.Fatalf("call 5 (cached): got (%q, %v), want (%q, nil)", got5, err, "abc123ef")
	}
	if gotHits := hits.Load(); gotHits != 4 {
		t.Errorf("call 5 should hit cache: hits = %d, want 4", gotHits)
	}

	// Direct invalid inputs and canceled context must fail immediately with zero extra HTTP hits.
	if _, err := resolver.ResolveSchemaRevision(ctx, "my-project", "my-schema@"); err == nil {
		t.Errorf("expected error for invalid schemaID 'my-schema@', got nil")
	}
	if _, err := resolver.ResolveSchemaRevision(ctx, "bad project", "my-schema"); err == nil {
		t.Errorf("expected error for invalid projectID 'bad project', got nil")
	}
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := resolver.ResolveSchemaRevision(canceledCtx, "my-project", "other-schema"); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if gotHits := hits.Load(); gotHits != 4 {
		t.Errorf("invalid inputs and canceled ctx must not trigger HTTP calls: hits = %d, want 4", gotHits)
	}
}

func TestNewMapper_NoRedundantKRMResolver(t *testing.T) {
	ctx := context.Background()
	krm := NewKRMProjectNumberResolver(nil, nil)
	staticRes, err := NewStaticProjectNumberResolver(map[string]string{"static-proj": "111111111111"})
	if err != nil {
		t.Fatalf("NewStaticProjectNumberResolver failed: %v", err)
	}
	chainWithKRM := NewChainProjectNumberResolver(staticRes, krm)

	mChain := NewMapper(WithProjectNumberResolver(chainWithKRM))
	if mChain.effectiveResolver != chainWithKRM {
		t.Errorf("expected mChain.effectiveResolver to preserve exact chainWithKRM pointer without wrapping")
	}

	mKRM := NewMapper(WithProjectNumberResolver(krm))
	if mKRM.effectiveResolver != krm {
		t.Errorf("expected mKRM.effectiveResolver to preserve exact krm pointer without wrapping")
	}

	// Typed-nil resolvers must safely initialize a working KRMProjectNumberResolver without panicking.
	var nilKRM *KRMProjectNumberResolver
	var nilStatic *StaticProjectNumberResolver
	var nilChain *ChainProjectNumberResolver
	projObj := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: typed-nil-proj
  namespace: default
spec:
  name: Typed Nil Project
status:
  number: "123456789012"
`)
	svcObj := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: typed-nil-proj
spec: {}
`)

	for _, tc := range []struct {
		name string
		res  ProjectNumberResolver
	}{
		{name: "typed-nil KRM", res: nilKRM},
		{name: "typed-nil Static", res: nilStatic},
		{name: "typed-nil Chain", res: nilChain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMapper(WithProjectNumberResolver(tc.res), WithProjectObjects([]*unstructured.Unstructured{projObj}))
			if _, ok := m.effectiveResolver.(*KRMProjectNumberResolver); !ok {
				t.Fatalf("effectiveResolver type = %T, want *KRMProjectNumberResolver", m.effectiveResolver)
			}
			res := m.ResourceToCAISURL(ctx, svcObj)
			want := "//serviceusage.googleapis.com/projects/123456789012/services/secretmanager.googleapis.com"
			if res.CAISURL != want || res.Error != "" {
				t.Errorf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, want, "")
			}
		})
	}
}

type fakeClusterReader struct {
	backing *InMemoryReader

	mu               sync.Mutex
	clusterListErr   error
	nsListErr        error
	getErr           error
	getCalls         int
	clusterListCalls int
	nsListCalls      map[string]int
}

func newFakeClusterReader(objs []*unstructured.Unstructured) *fakeClusterReader {
	return &fakeClusterReader{
		backing:     NewInMemoryReader(NewScheme(), objs),
		nsListCalls: make(map[string]int),
	}
}

func (f *fakeClusterReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	f.mu.Lock()
	f.getCalls++
	err := f.getErr
	f.mu.Unlock()
	if err != nil {
		return err
	}
	return f.backing.Get(ctx, key, obj, opts...)
}

func (f *fakeClusterReader) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	listOpts := &client.ListOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt.ApplyToList(listOpts)
		}
	}

	f.mu.Lock()
	if listOpts.Namespace == "" {
		f.clusterListCalls++
		err := f.clusterListErr
		f.mu.Unlock()
		if err != nil {
			return err
		}
	} else {
		f.nsListCalls[listOpts.Namespace]++
		err := f.nsListErr
		f.mu.Unlock()
		if err != nil {
			return err
		}
	}
	return f.backing.List(ctx, list, opts...)
}

func (f *fakeClusterReader) counts() (getCalls, clusterListCalls int, nsListCalls map[string]int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := make(map[string]int, len(f.nsListCalls))
	for k, v := range f.nsListCalls {
		copied[k] = v
	}
	return f.getCalls, f.clusterListCalls, copied
}

func TestKRMProjectNumberResolver_NamespaceRBACFallbackAndTransientRetry(t *testing.T) {
	ctx := context.Background()

	teamProject := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: proj-cr
  namespace: team-ns
spec:
  name: Team Project
  resourceID: team-gcp-project
status:
  number: "123456789012"
`)
	teamService := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: team-gcp-project
spec: {}
`)
	unmappedTeamService := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: pubsub.googleapis.com
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: missing-proj
spec: {}
`)

	t.Run("namespace-scoped RBAC fallback when cluster-wide List is Forbidden", func(t *testing.T) {
		reader := newFakeClusterReader([]*unstructured.Unstructured{teamProject})
		reader.clusterListErr = apierrors.NewForbidden(
			schema.GroupResource{Group: resourceManagerGroup, Resource: "projects"},
			"",
			errors.New("cluster-scoped list forbidden"),
		)

		mapper := NewMapper(WithReader(reader))
		res := mapper.ResourceToCAISURL(ctx, teamService)
		want := "//serviceusage.googleapis.com/projects/123456789012/services/secretmanager.googleapis.com"
		if res.CAISURL != want || res.Error != "" {
			t.Fatalf("got (%q, %q), want (%q, %q)", res.CAISURL, res.Error, want, "")
		}

		_, clusterCalls, nsCalls := reader.counts()
		if clusterCalls != 1 || nsCalls["team-ns"] != 1 {
			t.Fatalf("after first resolve: clusterCalls=%d nsCalls[team-ns]=%d, want 1 and 1", clusterCalls, nsCalls["team-ns"])
		}

		// Resolving an unmapped project in the same namespace must reuse the listedNamespaces["team-ns"] cache.
		resMissing := mapper.ResourceToCAISURL(ctx, unmappedTeamService)
		if resMissing.CAISURL != "unknown" || !strings.Contains(resMissing.Error, "missing-proj") {
			t.Fatalf("unmapped project got (%q, %q), want unknown + missing-proj error", resMissing.CAISURL, resMissing.Error)
		}
		_, clusterCalls2, nsCalls2 := reader.counts()
		if clusterCalls2 != 1 || nsCalls2["team-ns"] != 1 {
			t.Errorf("cached namespace list should not re-list: clusterCalls=%d nsCalls[team-ns]=%d, want 1 and 1", clusterCalls2, nsCalls2["team-ns"])
		}
	})

	t.Run("transient List failure is not latched and succeeds on retry", func(t *testing.T) {
		reader := newFakeClusterReader([]*unstructured.Unstructured{teamProject})
		reader.clusterListErr = errors.New("transient apiserver unavailable")
		reader.nsListErr = errors.New("transient apiserver unavailable")
		resolver := NewKRMProjectNumberResolver(reader, nil)

		num1, err1 := resolver.resolveProjectNumberForObject(ctx, teamService, "team-gcp-project")
		if err1 != nil || num1 != "" {
			t.Fatalf("call 1 (transient failure): got (%q, %v), want (\"\", nil)", num1, err1)
		}

		reader.mu.Lock()
		reader.clusterListErr = nil
		reader.nsListErr = nil
		reader.mu.Unlock()

		num2, err2 := resolver.resolveProjectNumberForObject(ctx, teamService, "team-gcp-project")
		if err2 != nil || num2 != "123456789012" {
			t.Fatalf("call 2 (retry): got (%q, %v), want (%q, nil)", num2, err2, "123456789012")
		}
		_, clusterCalls2, _ := reader.counts()
		if clusterCalls2 != 2 {
			t.Fatalf("call 2: clusterListCalls = %d, want 2", clusterCalls2)
		}

		// Subsequent lookup for unmapped project must hit clusterListed cache without another List.
		num3, err3 := resolver.resolveProjectNumberForObject(ctx, unmappedTeamService, "missing-proj")
		if err3 != nil || num3 != "" {
			t.Fatalf("call 3 (unmapped after clusterListed): got (%q, %v), want (\"\", nil)", num3, err3)
		}
		_, clusterCalls3, _ := reader.counts()
		if clusterCalls3 != 2 {
			t.Errorf("call 3 should use clusterListed cache: clusterListCalls = %d, want 2", clusterCalls3)
		}
	})

	t.Run("canceled context short-circuits before Get and List without latching", func(t *testing.T) {
		reader := newFakeClusterReader([]*unstructured.Unstructured{teamProject})
		resolver := NewKRMProjectNumberResolver(reader, nil)

		svcWithRef := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: team-ns
spec:
  projectRef:
    name: proj-cr
`)
		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()

		if _, err := resolver.resolveProjectNumberForObject(canceledCtx, svcWithRef, "team-gcp-project"); !errors.Is(err, context.Canceled) {
			t.Errorf("canceled Get path: err = %v, want context.Canceled", err)
		}
		if _, err := resolver.resolveProjectNumberForObject(canceledCtx, teamService, "team-gcp-project"); !errors.Is(err, context.Canceled) {
			t.Errorf("canceled List path: err = %v, want context.Canceled", err)
		}

		getCalls, clusterCalls, nsCalls := reader.counts()
		if getCalls != 0 || clusterCalls != 0 || len(nsCalls) != 0 {
			t.Fatalf("canceled ctx must not call reader: get=%d cluster=%d ns=%v", getCalls, clusterCalls, nsCalls)
		}

		// Live context must succeed afterward without any latched failure.
		num, err := resolver.resolveProjectNumberForObject(ctx, teamService, "team-gcp-project")
		if err != nil || num != "123456789012" {
			t.Fatalf("live retry after canceled ctx: got (%q, %v), want (%q, nil)", num, err, "123456789012")
		}
	})
}

func TestCRMProjectNumberResolver_RejectsNonCanonicalAndInvalidIDs(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/123456789012","projectId":"my-project"}`))
	}))
	defer srv.Close()

	ctx := context.Background()
	resolver, err := NewCRMProjectNumberResolver(
		ctx,
		"",
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewCRMProjectNumberResolver failed: %v", err)
	}
	defer func() {
		if err := resolver.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	}()

	badIDs := []string{
		"012345",
		"+12345",
		"0",
		"-12345",
		"9223372036854775808",
		"99999999999999999999",
		"projects/ my-project",
		"my project",
		"",
		"..",
		"my?project",
	}
	for _, id := range badIDs {
		got, err := resolver.ResolveProjectNumber(ctx, id)
		if got != "" || err == nil {
			t.Errorf("ResolveProjectNumber(%q) = (%q, %v), want (\"\", non-nil error)", id, got, err)
		}
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := resolver.ResolveProjectNumber(canceledCtx, "my-project"); got != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("ResolveProjectNumber(canceledCtx) = (%q, %v), want (\"\", context.Canceled)", got, err)
	}

	if gotHits := hits.Load(); gotHits != 0 {
		t.Errorf("expected 0 HTTP calls for invalid/non-canonical IDs and canceled ctx, got %d", gotHits)
	}
}

type funcProjectNumberResolver struct {
	fn    func(ctx context.Context, projectID string) (string, error)
	calls atomic.Int32
}

func (f *funcProjectNumberResolver) ResolveProjectNumber(ctx context.Context, projectID string) (string, error) {
	f.calls.Add(1)
	return f.fn(ctx, projectID)
}

func TestChainProjectNumberResolver_ErrorHandling(t *testing.T) {
	ctx := context.Background()

	t.Run("continues on all NotFound error types", func(t *testing.T) {
		srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"project not found","status":"NOT_FOUND"}}`))
		}))
		defer srv404.Close()

		crm404, err := NewCRMProjectNumberResolver(ctx, "", option.WithEndpoint(srv404.URL), option.WithoutAuthentication())
		if err != nil {
			t.Fatalf("NewCRMProjectNumberResolver failed: %v", err)
		}
		defer func() {
			if err := crm404.Close(); err != nil {
				t.Errorf("Close failed: %v", err)
			}
		}()

		cases := []struct {
			name string
			r1   ProjectNumberResolver
		}{
			{
				name: "ErrProjectNumberNotFound",
				r1:   &fakeProjectNumberResolver{err: ErrProjectNumberNotFound},
			},
			{
				name: "wrapped ErrProjectNumberNotFound",
				r1:   &fakeProjectNumberResolver{err: fmt.Errorf("wrap: %w", ErrProjectNumberNotFound)},
			},
			{
				name: "Kubernetes apierrors NotFound",
				r1:   &fakeProjectNumberResolver{err: apierrors.NewNotFound(schema.GroupResource{Group: resourceManagerGroup, Resource: "projects"}, "my-project")},
			},
			{
				name: "gRPC status codes.NotFound",
				r1:   &fakeProjectNumberResolver{err: status.Error(codes.NotFound, "project not found")},
			},
			{
				name: "googleapi HTTP 404",
				r1:   &fakeProjectNumberResolver{err: &googleapi.Error{Code: http.StatusNotFound, Message: "not found"}},
			},
			{
				name: "CRMProjectNumberResolver HTTP 404",
				r1:   crm404,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				r2 := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "123456789012"}}
				chain := NewChainProjectNumberResolver(tc.r1, r2)
				got, err := chain.ResolveProjectNumber(ctx, "my-project")
				if err != nil || got != "123456789012" {
					t.Errorf("got (%q, %v), want (%q, nil)", got, err, "123456789012")
				}
				if r2.calls.Load() != 1 {
					t.Errorf("expected fallback resolver r2 to be called once, got %d", r2.calls.Load())
				}
			})
		}
	})

	t.Run("stops immediately on genuine non-NotFound errors", func(t *testing.T) {
		srv403 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"message":"permission denied","status":"PERMISSION_DENIED"}}`))
		}))
		defer srv403.Close()

		crm403, err := NewCRMProjectNumberResolver(ctx, "", option.WithEndpoint(srv403.URL), option.WithoutAuthentication())
		if err != nil {
			t.Fatalf("NewCRMProjectNumberResolver failed: %v", err)
		}
		defer func() {
			if err := crm403.Close(); err != nil {
				t.Errorf("Close failed: %v", err)
			}
		}()

		errNetwork := errors.New("network unreachable")
		cases := []struct {
			name      string
			r1        ProjectNumberResolver
			wantErrIs error
			wantSub   string
		}{
			{
				name:    "gRPC PermissionDenied",
				r1:      &fakeProjectNumberResolver{err: status.Error(codes.PermissionDenied, "denied")},
				wantSub: "denied",
			},
			{
				name:    "googleapi HTTP 403",
				r1:      &fakeProjectNumberResolver{err: &googleapi.Error{Code: http.StatusForbidden, Message: "forbidden"}},
				wantSub: "forbidden",
			},
			{
				name:      "generic network error",
				r1:        &fakeProjectNumberResolver{err: errNetwork},
				wantErrIs: errNetwork,
			},
			{
				name:    "CRMProjectNumberResolver HTTP 403",
				r1:      crm403,
				wantSub: "403",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				r2 := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "123456789012"}}
				chain := NewChainProjectNumberResolver(tc.r1, r2)
				got, err := chain.ResolveProjectNumber(ctx, "my-project")
				if got != "" || err == nil {
					t.Fatalf("got (%q, %v), want (\"\", non-nil error)", got, err)
				}
				if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
					t.Errorf("err = %v, want errors.Is(%v)", err, tc.wantErrIs)
				}
				if tc.wantSub != "" && !strings.Contains(err.Error(), tc.wantSub) {
					t.Errorf("err = %q, want substring %q", err.Error(), tc.wantSub)
				}
				if r2.calls.Load() != 0 {
					t.Errorf("downstream resolver r2 must not be called on non-NotFound error, got %d calls", r2.calls.Load())
				}
			})
		}
	})

	t.Run("stops immediately on canceled context", func(t *testing.T) {
		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()

		r1 := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "111111111111"}}
		r2 := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "222222222222"}}
		chain := NewChainProjectNumberResolver(r1, r2)
		if got, err := chain.ResolveProjectNumber(canceledCtx, "my-project"); got != "" || !errors.Is(err, context.Canceled) {
			t.Errorf("pre-canceled ctx: got (%q, %v), want (\"\", context.Canceled)", got, err)
		}
		if r1.calls.Load() != 0 || r2.calls.Load() != 0 {
			t.Errorf("pre-canceled ctx must call zero resolvers: r1=%d r2=%d", r1.calls.Load(), r2.calls.Load())
		}

		midCtx, midCancel := context.WithCancel(ctx)
		cancelingR1 := &funcProjectNumberResolver{
			fn: func(_ context.Context, _ string) (string, error) {
				midCancel()
				return "", ErrProjectNumberNotFound
			},
		}
		r2Mid := &fakeProjectNumberResolver{numbers: map[string]string{"my-project": "222222222222"}}
		chainMid := NewChainProjectNumberResolver(cancelingR1, r2Mid)
		if got, err := chainMid.ResolveProjectNumber(midCtx, "my-project"); got != "" || !errors.Is(err, context.Canceled) {
			t.Errorf("mid-chain cancel: got (%q, %v), want (\"\", context.Canceled)", got, err)
		}
		if r2Mid.calls.Load() != 0 {
			t.Errorf("mid-chain cancel must not invoke r2, got %d calls", r2Mid.calls.Load())
		}
	})
}

func TestMapper_ConcurrentAccessRace(t *testing.T) {
	ctx := context.Background()

	crmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/projects/crm-proj" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/333333333333","projectId":"crm-proj"}`))
	}))
	defer crmSrv.Close()

	pubsubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/crm-proj/schemas/my-schema" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/crm-proj/schemas/my-schema","revisionId":"rev12345"}`))
	}))
	defer pubsubSrv.Close()

	staticRes, err := NewStaticProjectNumberResolver(map[string]string{"static-proj": "111111111111"})
	if err != nil {
		t.Fatalf("NewStaticProjectNumberResolver failed: %v", err)
	}
	crmRes, err := NewCRMProjectNumberResolver(ctx, "", option.WithEndpoint(crmSrv.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("NewCRMProjectNumberResolver failed: %v", err)
	}
	defer func() {
		if err := crmRes.Close(); err != nil {
			t.Errorf("crmRes.Close failed: %v", err)
		}
	}()
	schemaRes, err := NewPubSubSchemaRevisionResolver(ctx, "", option.WithEndpoint(pubsubSrv.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("NewPubSubSchemaRevisionResolver failed: %v", err)
	}
	defer func() {
		if err := schemaRes.Close(); err != nil {
			t.Errorf("schemaRes.Close failed: %v", err)
		}
	}()

	krmProject := mustParseSingleYAML(t, `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: krm-proj-cr
  namespace: team-ns
spec:
  name: KRM Project
  resourceID: krm-proj
status:
  number: "222222222222"
`)
	reader := newFakeClusterReader([]*unstructured.Unstructured{krmProject})
	reader.clusterListErr = apierrors.NewForbidden(
		schema.GroupResource{Group: resourceManagerGroup, Resource: "projects"},
		"",
		errors.New("cluster list forbidden"),
	)
	krmRes := NewKRMProjectNumberResolver(reader, nil)

	mapper := NewMapper(
		WithReader(reader),
		WithProjectNumberResolver(NewChainProjectNumberResolver(staticRes, krmRes, crmRes)),
		WithSchemaRevisionResolver(schemaRes),
	)

	staticSvc := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: storage.googleapis.com
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: static-proj
spec: {}
`)
	krmSvc := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: pubsub.googleapis.com
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: krm-proj
spec: {}
`)
	crmSvc := mustParseSingleYAML(t, `
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: crm-proj
spec: {}
`)
	schemaObj := mustParseSingleYAML(t, `
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubSchema
metadata:
  name: my-schema
  namespace: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: crm-proj
spec:
  type: AVRO
`)

	wantByKindName := map[string]string{
		"Service/storage.googleapis.com":       "//serviceusage.googleapis.com/projects/111111111111/services/storage.googleapis.com",
		"Service/pubsub.googleapis.com":        "//serviceusage.googleapis.com/projects/222222222222/services/pubsub.googleapis.com",
		"Service/secretmanager.googleapis.com": "//serviceusage.googleapis.com/projects/333333333333/services/secretmanager.googleapis.com",
		"PubSubSchema/my-schema":               "//pubsub.googleapis.com/projects/crm-proj/schemas/my-schema@rev12345",
	}

	var (
		wg      sync.WaitGroup
		errMu   sync.Mutex
		errList []string
	)
	recordErr := func(msg string) {
		errMu.Lock()
		errList = append(errList, msg)
		errMu.Unlock()
	}

	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			batch := []*unstructured.Unstructured{
				staticSvc.DeepCopy(),
				krmSvc.DeepCopy(),
				crmSvc.DeepCopy(),
				schemaObj.DeepCopy(),
			}
			for iter := 0; iter < 10; iter++ {
				if (gid+iter)%2 == 0 {
					for _, obj := range batch {
						res := mapper.ResourceToCAISURL(ctx, obj)
						key := res.Kind + "/" + res.Name
						if want := wantByKindName[key]; res.CAISURL != want || res.Error != "" {
							recordErr(fmt.Sprintf("g=%d iter=%d %s: got (%q, %q), want (%q, \"\")", gid, iter, key, res.CAISURL, res.Error, want))
						}
					}
				} else {
					results, err := mapper.MapObjects(ctx, batch)
					if err != nil {
						recordErr(fmt.Sprintf("g=%d iter=%d MapObjects err: %v", gid, iter, err))
						continue
					}
					if len(results) != len(batch) {
						recordErr(fmt.Sprintf("g=%d iter=%d MapObjects len=%d, want %d", gid, iter, len(results), len(batch)))
						continue
					}
					for _, res := range results {
						key := res.Kind + "/" + res.Name
						if want := wantByKindName[key]; res.CAISURL != want || res.Error != "" {
							recordErr(fmt.Sprintf("g=%d iter=%d batch %s: got (%q, %q), want (%q, \"\")", gid, iter, key, res.CAISURL, res.Error, want))
						}
					}
				}
			}
		}(g)
	}
	wg.Wait()

	if len(errList) > 0 {
		t.Fatalf("concurrent Mapper test had %d errors; first: %s", len(errList), errList[0])
	}
}

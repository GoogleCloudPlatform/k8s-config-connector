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
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis"
	loggingv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/objects"
	"google.golang.org/api/option"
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

	invalidEntries := [][]string{
		{"missing-equals"},
		{"=123456789012"},
		{"my-project="},
		{"my-project=012345"},
		{"my-project=0"},
		{"my-project=abc123"},
		{"a/b=123456789012"},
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
		name      string
		yaml      string
		wantURL   string
		wantError bool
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
			wantURL:   "unknown",
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParseSingleYAML(t, tc.yaml)
			res := mapper.ResourceToCAISURL(ctx, u)
			if res.CAISURL != tc.wantURL {
				t.Errorf("CAISURL = %q, want %q (error=%q)", res.CAISURL, tc.wantURL, res.Error)
			}
			if tc.wantError && res.Error == "" {
				t.Errorf("expected non-empty error, got empty")
			}
			if !tc.wantError && res.Error != "" {
				t.Errorf("expected empty error, got %q", res.Error)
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

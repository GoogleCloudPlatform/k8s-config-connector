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

package spanner

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSpannerInstanceDelete_ForceDestroy(t *testing.T) {
	const instance = "/v1/projects/test-project/instances/test-instance"
	const backup = instance + "/backups/test-backup"

	tests := []struct {
		name         string
		forceDestroy string
		wantErr      bool
		wantCalls    []string
	}{
		{
			name:         "true deletes backups before the instance",
			forceDestroy: "true",
			wantCalls:    []string{"GET " + instance + "/backups", "DELETE " + backup, "DELETE " + instance},
		},
		{
			name:         "false keeps backups",
			forceDestroy: "false",
			wantErr:      true,
			wantCalls:    []string{"DELETE " + instance},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			var calls []string
			hasBackup := true
			transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				calls = append(calls, req.Method+" "+req.URL.Path)
				status, body := http.StatusOK, "{}"
				switch {
				case req.Method == http.MethodGet && req.URL.Path == instance+"/backups":
					body = `{"backups":[{"name":"` + strings.TrimPrefix(backup, "/v1/") + `"}]}`
				case req.Method == http.MethodDelete && req.URL.Path == backup:
					hasBackup = false
				case req.Method == http.MethodDelete && req.URL.Path == instance && hasBackup:
					status = http.StatusBadRequest
					body = `{"error":{"code":400,"message":"Cannot delete instance test-instance as it contains backups."}}`
				}
				return &http.Response{
					StatusCode: status,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    req,
				}, nil
			})

			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(krm.SpannerInstanceGVK)
			u.SetName("test-instance")
			u.SetNamespace("test-ns")
			u.SetAnnotations(map[string]string{
				"cnrm.cloud.google.com/project-id":    "test-project",
				"cnrm.cloud.google.com/force-destroy": tc.forceDestroy,
			})

			model := &modelSpannerInstance{config: &config.ControllerConfig{HTTPClient: &http.Client{Transport: transport}}}
			adapter, err := model.AdapterForObject(ctx, &directbase.AdapterForObjectOperation{
				Object: u,
				Reader: fake.NewClientBuilder().WithScheme(runtime.NewScheme()).Build(),
			})
			if err != nil {
				t.Fatalf("AdapterForObject: %v", err)
			}

			_, err = adapter.Delete(ctx, &directbase.DeleteOperation{})
			if (err != nil) != tc.wantErr {
				t.Errorf("Delete error = %v, wantErr %v", err, tc.wantErr)
			}
			if !slices.Equal(calls, tc.wantCalls) {
				t.Errorf("calls = %q, want %q", calls, tc.wantCalls)
			}
		})
	}
}

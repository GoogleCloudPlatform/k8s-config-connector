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

package sql

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
	"google.golang.org/api/option"
	api "google.golang.org/api/sqladmin/v1beta4"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newFailingOperationsService(t *testing.T) *api.OperationsService {
	t.Helper()
	httpClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":500,"message":"internal error"}}`)),
			}, nil
		}),
	}
	svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatalf("failed to create sqladmin service: %v", err)
	}
	return svc.Operations
}

func TestPollForLROCompletion_NoNilDerefOnGetError(t *testing.T) {
	opsClient := newFailingOperationsService(t)

	t.Run("SQLInstance", func(t *testing.T) {
		a := &sqlInstanceAdapter{
			projectID:           "test-project",
			resourceID:          "test-instance",
			sqlOperationsClient: opsClient,
		}
		err := a.pollForLROCompletion(context.Background(), &api.Operation{Name: "op-123", Status: "RUNNING"}, "delete")
		if err == nil {
			t.Fatal("expected error when Operations.Get fails, got nil")
		}
		if !strings.Contains(err.Error(), "op-123") {
			t.Errorf("expected error to contain operation name op-123, got: %v", err)
		}
	})

	t.Run("SQLSSLCert", func(t *testing.T) {
		a := &sqlSSLCertAdapter{
			id:                  &krm.SQLSSLCertIdentity{Project: "test-project", Instance: "test-instance", Sha1Fingerprint: "abc"},
			sqlOperationsClient: opsClient,
		}
		err := a.pollForLROCompletion(context.Background(), &api.Operation{Name: "op-456", Status: "RUNNING"}, "deleting")
		if err == nil {
			t.Fatal("expected error when Operations.Get fails, got nil")
		}
		if !strings.Contains(err.Error(), "op-456") {
			t.Errorf("expected error to contain operation name op-456, got: %v", err)
		}
	})
}

func TestPollForLROCompletion_ReturnsOperationError(t *testing.T) {
	a := &sqlInstanceAdapter{
		projectID:  "test-project",
		resourceID: "test-instance",
	}

	t.Run("code only", func(t *testing.T) {
		op := &api.Operation{
			Name:   "op-internal",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{Code: "INTERNAL"},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "update")
		if err == nil {
			t.Fatal("expected error for failed DONE operation, got nil")
		}
		if !strings.Contains(err.Error(), "op-internal") || !strings.Contains(err.Error(), "INTERNAL") {
			t.Errorf("expected error to mention operation name and code, got: %v", err)
		}
	})

	t.Run("code and message", func(t *testing.T) {
		op := &api.Operation{
			Name:   "op-invalid",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{Code: "INVALID_ARGUMENT", Message: "invalid network attachment"},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "networkAttachmentUri patch")
		if err == nil {
			t.Fatal("expected error for failed DONE operation, got nil")
		}
		if !strings.Contains(err.Error(), "INVALID_ARGUMENT: invalid network attachment") {
			t.Errorf("expected error to contain code and message, got: %v", err)
		}
	})
}

func TestPollForLROCompletion_DoneWithError(t *testing.T) {
	t.Run("SQLInstance", func(t *testing.T) {
		a := &sqlInstanceAdapter{
			projectID:  "test-project",
			resourceID: "test-instance",
		}
		op := &api.Operation{
			Name:   "op-err-instance",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{
						Code:    "INVALID_CONFIGURATION",
						Message: "the configuration is invalid",
					},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "updating")
		if err == nil {
			t.Fatal("expected error when operation fails with error, got nil")
		}
		for _, sub := range []string{"test-instance", "updating", "op-err-instance", "INVALID_CONFIGURATION", "the configuration is invalid"} {
			if !strings.Contains(err.Error(), sub) {
				t.Errorf("expected error to contain %q, got: %v", sub, err)
			}
		}
	})

	t.Run("SQLSSLCert", func(t *testing.T) {
		a := &sqlSSLCertAdapter{
			id: &krm.SQLSSLCertIdentity{Project: "test-project", Instance: "test-instance", Sha1Fingerprint: "abc"},
		}
		op := &api.Operation{
			Name:   "op-err-cert",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{
						Code:    "CERT_ERROR",
						Message: "failed to create cert",
					},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "creating")
		if err == nil {
			t.Fatal("expected error when operation fails with error, got nil")
		}
		for _, sub := range []string{"test-instance", "creating", "op-err-cert", "CERT_ERROR", "failed to create cert"} {
			if !strings.Contains(err.Error(), sub) {
				t.Errorf("expected error to contain %q, got: %v", sub, err)
			}
		}
	})
}

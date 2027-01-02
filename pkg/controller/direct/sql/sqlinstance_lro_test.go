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
	"fmt"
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

func TestWaitForInstanceRunnable(t *testing.T) {
	t.Run("Immediate RUNNABLE", func(t *testing.T) {
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"name":"test-instance","state":"RUNNABLE"}`)),
				}, nil
			}),
		}
		svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatalf("failed to create sqladmin service: %v", err)
		}
		a := &sqlInstanceAdapter{
			projectID:          "test-project",
			resourceID:         "test-instance",
			desired:            &krm.SQLInstance{},
			sqlInstancesClient: svc.Instances,
		}
		a.desired.Name = "test-instance"
		inst, err := a.waitForInstanceRunnable(context.Background())
		if err != nil {
			t.Fatalf("expected nil error, got: %v", err)
		}
		if inst.State != "RUNNABLE" {
			t.Errorf("expected state RUNNABLE, got: %s", inst.State)
		}
	})

	t.Run("Transitions to RUNNABLE", func(t *testing.T) {
		callCount := 0
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				callCount++
				state := "PENDING_CREATE"
				if callCount > 1 {
					state = "RUNNABLE"
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"name":"test-instance","state":"%s"}`, state))),
				}, nil
			}),
		}
		svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatalf("failed to create sqladmin service: %v", err)
		}
		a := &sqlInstanceAdapter{
			projectID:          "test-project",
			resourceID:         "test-instance",
			desired:            &krm.SQLInstance{},
			sqlInstancesClient: svc.Instances,
		}
		a.desired.Name = "test-instance"
		inst, err := a.waitForInstanceRunnable(context.Background())
		if err != nil {
			t.Fatalf("expected nil error, got: %v", err)
		}
		if inst.State != "RUNNABLE" {
			t.Errorf("expected state RUNNABLE, got: %s", inst.State)
		}
		if callCount != 2 {
			t.Errorf("expected 2 calls, got %d", callCount)
		}
	})

	t.Run("Instance FAILED", func(t *testing.T) {
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"name":"test-instance","state":"FAILED"}`)),
				}, nil
			}),
		}
		svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatalf("failed to create sqladmin service: %v", err)
		}
		a := &sqlInstanceAdapter{
			projectID:          "test-project",
			resourceID:         "test-instance",
			desired:            &krm.SQLInstance{},
			sqlInstancesClient: svc.Instances,
		}
		a.desired.Name = "test-instance"
		_, err = a.waitForInstanceRunnable(context.Background())
		if err == nil {
			t.Fatal("expected error for FAILED instance, got nil")
		}
		if !strings.Contains(err.Error(), "FAILED") {
			t.Errorf("expected error to mention FAILED, got: %v", err)
		}
	})

	t.Run("Instance SUSPENDED fails fast", func(t *testing.T) {
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"name":"test-instance","state":"SUSPENDED"}`)),
				}, nil
			}),
		}
		svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatalf("failed to create sqladmin service: %v", err)
		}
		a := &sqlInstanceAdapter{
			projectID:          "test-project",
			resourceID:         "test-instance",
			desired:            &krm.SQLInstance{},
			sqlInstancesClient: svc.Instances,
		}
		a.desired.Name = "test-instance"
		_, err = a.waitForInstanceRunnable(context.Background())
		if err == nil {
			t.Fatal("expected error for SUSPENDED instance, got nil")
		}
		if !strings.Contains(err.Error(), "SUSPENDED") {
			t.Errorf("expected error to mention SUSPENDED, got: %v", err)
		}
	})

	t.Run("Transient MAINTENANCE transitions to RUNNABLE", func(t *testing.T) {
		callCount := 0
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				callCount++
				state := "MAINTENANCE"
				if callCount > 1 {
					state = "RUNNABLE"
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"name":"test-instance","state":"%s"}`, state))),
				}, nil
			}),
		}
		svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatalf("failed to create sqladmin service: %v", err)
		}
		a := &sqlInstanceAdapter{
			projectID:          "test-project",
			resourceID:         "test-instance",
			desired:            &krm.SQLInstance{},
			sqlInstancesClient: svc.Instances,
		}
		a.desired.Name = "test-instance"
		inst, err := a.waitForInstanceRunnable(context.Background())
		if err != nil {
			t.Fatalf("expected nil error, got: %v", err)
		}
		if inst.State != "RUNNABLE" {
			t.Errorf("expected state RUNNABLE, got: %s", inst.State)
		}
		if callCount != 2 {
			t.Errorf("expected 2 calls, got %d", callCount)
		}
	})
}

func TestPollForLROCompletion_OpError(t *testing.T) {
	t.Run("SQLInstance with code and message", func(t *testing.T) {
		a := &sqlInstanceAdapter{
			projectID:  "test-project",
			resourceID: "test-instance",
		}
		op := &api.Operation{
			Name:   "op-test",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{Code: "INTERNAL_ERROR", Message: "something broke"},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "create")
		if err == nil {
			t.Fatal("expected error on op.Error, got nil")
		}
		if !strings.Contains(err.Error(), "INTERNAL_ERROR") || !strings.Contains(err.Error(), "something broke") {
			t.Errorf("expected error to contain code and message, got: %v", err)
		}
	})

	t.Run("SQLInstance with empty Errors slice", func(t *testing.T) {
		a := &sqlInstanceAdapter{
			projectID:  "test-project",
			resourceID: "test-instance",
		}
		op := &api.Operation{
			Name:   "op-test-empty",
			Status: "DONE",
			Error:  &api.OperationErrors{},
		}
		err := a.pollForLROCompletion(context.Background(), op, "create")
		if err == nil {
			t.Fatal("expected error on empty op.Error, got nil")
		}
		if !strings.Contains(err.Error(), "failed with error") {
			t.Errorf("expected error to mention failed with error, got: %v", err)
		}
	})

	t.Run("SQLSSLCert with code and message", func(t *testing.T) {
		a := &sqlSSLCertAdapter{
			id: &krm.SQLSSLCertIdentity{Project: "test-project", Instance: "test-instance", Sha1Fingerprint: "abc"},
		}
		op := &api.Operation{
			Name:   "op-cert-test",
			Status: "DONE",
			Error: &api.OperationErrors{
				Errors: []*api.OperationError{
					{Code: "PERMISSION_DENIED", Message: "access denied"},
				},
			},
		}
		err := a.pollForLROCompletion(context.Background(), op, "creating")
		if err == nil {
			t.Fatal("expected error on op.Error, got nil")
		}
		if !strings.Contains(err.Error(), "PERMISSION_DENIED") || !strings.Contains(err.Error(), "access denied") {
			t.Errorf("expected error to contain code and message, got: %v", err)
		}
	})

	t.Run("SQLInstance success on DONE without error", func(t *testing.T) {
		a := &sqlInstanceAdapter{
			projectID:  "test-project",
			resourceID: "test-instance",
		}
		op := &api.Operation{
			Name:   "op-success",
			Status: "DONE",
		}
		err := a.pollForLROCompletion(context.Background(), op, "create")
		if err != nil {
			t.Fatalf("expected nil error on success, got: %v", err)
		}
	})
}

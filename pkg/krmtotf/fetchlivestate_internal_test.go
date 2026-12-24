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

package krmtotf

import (
	"context"
	"errors"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	tfschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestIsBigQueryTableSchemaOrBadRequestError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "schema error from metastore",
			err:  errors.New("googleapi: Error 400: Incompatible schema updates from external metastore. Invalid schema update. Field column has changed mode from REQUIRED to NULLABLE"),
			want: true,
		},
		{
			name: "summary with 400 Bad Request",
			err:  errors.New("summary: googleapi: Error 400: Bad Request, detail: "),
			want: true,
		},
		{
			name: "contains Incompatible schema updates",
			err:  errors.New("Incompatible schema updates detected"),
			want: true,
		},
		{
			name: "contains Invalid schema update",
			err:  errors.New("Invalid schema update on table"),
			want: true,
		},
		{
			name: "permission denied 403 text",
			err:  errors.New("googleapi: Error 403: Forbidden, detail: Access Denied"),
			want: false,
		},
		{
			name: "unauthorized 401 text",
			err:  errors.New("googleapi: Error 401: Unauthorized"),
			want: false,
		},
		{
			name: "internal server error 500",
			err:  errors.New("googleapi: Error 500: Internal Server Error"),
			want: false,
		},
		{
			name: "service unavailable 503",
			err:  errors.New("googleapi: Error 503: Service Unavailable"),
			want: false,
		},
		{
			name: "context deadline exceeded",
			err:  errors.New("Get \"https://bigquery.googleapis.com\": context deadline exceeded"),
			want: false,
		},
		{
			name: "connection refused",
			err:  errors.New("dial tcp: lookup bigquery.googleapis.com: connection refused"),
			want: false,
		},
		{
			name: "unrelated error",
			err:  errors.New("unexpected EOF"),
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isBigQueryTableSchemaOrBadRequestError(tc.err)
			if got != tc.want {
				t.Errorf("isBigQueryTableSchemaOrBadRequestError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestFetchLiveStateFromID_BigQueryTable_DeletionSchemaError(t *testing.T) {
	ctx := context.Background()
	now := metav1.Now()

	tests := []struct {
		name              string
		kind              string
		deletionTimestamp *metav1.Time
		refreshDiag       diag.Diagnostics
		expectError       bool
	}{
		{
			name:              "BigQueryTable with schema error 400 during deletion succeeds",
			kind:              "BigQueryTable",
			deletionTimestamp: &now,
			refreshDiag:       diag.Errorf("googleapi: Error 400: Incompatible schema updates from external metastore. Invalid schema update. Field column has changed mode from REQUIRED to NULLABLE"),
			expectError:       false,
		},
		{
			name:              "BigQueryTable with permission error 403 during deletion fails",
			kind:              "BigQueryTable",
			deletionTimestamp: &now,
			refreshDiag:       diag.Errorf("googleapi: Error 403: Caller does not have permission"),
			expectError:       true,
		},
		{
			name:              "BigQueryTable with server error 500 during deletion fails",
			kind:              "BigQueryTable",
			deletionTimestamp: &now,
			refreshDiag:       diag.Errorf("googleapi: Error 500: Internal Server Error"),
			expectError:       true,
		},
		{
			name:              "BigQueryTable with schema error 400 NOT during deletion fails",
			kind:              "BigQueryTable",
			deletionTimestamp: nil,
			refreshDiag:       diag.Errorf("googleapi: Error 400: Incompatible schema updates from external metastore. Invalid schema update."),
			expectError:       true,
		},
		{
			name:              "Other kind (StorageBucket) with schema error 400 during deletion fails",
			kind:              "StorageBucket",
			deletionTimestamp: &now,
			refreshDiag:       diag.Errorf("googleapi: Error 400: Bad Request"),
			expectError:       true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := &Resource{
				Resource: k8s.Resource{
					TypeMeta: metav1.TypeMeta{
						Kind: tc.kind,
					},
				},
				ResourceConfig: v1alpha1.ResourceConfig{
					SkipImport: true,
				},
				TFResource: &tfschema.Resource{
					Schema: map[string]*tfschema.Schema{
						"table_id": {
							Type:     tfschema.TypeString,
							Optional: true,
						},
					},
					ReadContext: func(ctx context.Context, d *tfschema.ResourceData, m interface{}) diag.Diagnostics {
						return tc.refreshDiag
					},
				},
			}
			if tc.deletionTimestamp != nil {
				res.SetDeletionTimestamp(tc.deletionTimestamp)
			}

			provider := &tfschema.Provider{
				Schema: map[string]*tfschema.Schema{},
			}

			state, err := fetchLiveStateFromID(ctx, "projects/test/datasets/test/tables/test", res, provider, nil, nil)
			if tc.expectError {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
			} else {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}
				if state == nil {
					t.Fatalf("expected state, got nil")
				}
			}
		})
	}
}

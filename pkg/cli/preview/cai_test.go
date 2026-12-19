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
	"net/http"
	"reflect"
	"testing"
)

func TestParseCAIName_ValidFormats(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		wantService  string
		wantProject  string
		wantIsNum    bool
		wantLocation string
		wantType     string
		wantID       string
		wantRev      string
		wantSegs     []string
	}{
		{
			name:        "GCS bucket",
			raw:         "//storage.googleapis.com/my-bucket",
			wantService: "storage.googleapis.com",
			wantType:    "buckets",
			wantID:      "my-bucket",
			wantSegs:    []string{"buckets", "my-bucket"},
		},
		{
			name:        "PubSub topic with project ID",
			raw:         "//pubsub.googleapis.com/projects/my-project/topics/my-topic",
			wantService: "pubsub.googleapis.com",
			wantProject: "my-project",
			wantIsNum:   false,
			wantType:    "topics",
			wantID:      "my-topic",
			wantSegs:    []string{"topics", "my-topic"},
		},
		{
			name:        "BigQuery dataset with numeric project number",
			raw:         "//bigquery.googleapis.com/projects/123456789012/datasets/my_dataset",
			wantService: "bigquery.googleapis.com",
			wantProject: "123456789012",
			wantIsNum:   true,
			wantType:    "datasets",
			wantID:      "my_dataset",
			wantSegs:    []string{"datasets", "my_dataset"},
		},
		{
			name:         "Compute zonal instance",
			raw:          "//compute.googleapis.com/projects/my-project/zones/us-central1-a/instances/my-vm",
			wantService:  "compute.googleapis.com",
			wantProject:  "my-project",
			wantLocation: "us-central1-a",
			wantType:     "instances",
			wantID:       "my-vm",
			wantSegs:     []string{"zones", "us-central1-a", "instances", "my-vm"},
		},
		{
			name:        "PubSub schema with revision suffix",
			raw:         "//pubsub.googleapis.com/projects/123456/schemas/my-schema@rev1",
			wantService: "pubsub.googleapis.com",
			wantProject: "123456",
			wantIsNum:   true,
			wantType:    "schemas",
			wantID:      "my-schema",
			wantRev:     "rev1",
			wantSegs:    []string{"schemas", "my-schema"},
		},
		{
			name:        "IAM service account with email resource ID",
			raw:         "//iam.googleapis.com/projects/my-project/serviceAccounts/sa@my-project.iam.gserviceaccount.com",
			wantService: "iam.googleapis.com",
			wantProject: "my-project",
			wantIsNum:   false,
			wantType:    "serviceAccounts",
			wantID:      "sa@my-project.iam.gserviceaccount.com",
			wantRev:     "",
			wantSegs:    []string{"serviceAccounts", "sa@my-project.iam.gserviceaccount.com"},
		},
		{
			name:        "IAM service account key with email in parent segment",
			raw:         "//iam.googleapis.com/projects/my-project/serviceAccounts/sa@my-project.iam.gserviceaccount.com/keys/k1",
			wantService: "iam.googleapis.com",
			wantProject: "my-project",
			wantIsNum:   false,
			wantType:    "keys",
			wantID:      "k1",
			wantRev:     "",
			wantSegs:    []string{"serviceAccounts", "sa@my-project.iam.gserviceaccount.com", "keys", "k1"},
		},
		{
			name:        "GCS bucket with underscore project placeholder",
			raw:         "//storage.googleapis.com/projects/_/buckets/my-bucket",
			wantService: "storage.googleapis.com",
			wantProject: "",
			wantIsNum:   false,
			wantType:    "buckets",
			wantID:      "my-bucket",
			wantSegs:    []string{"buckets", "my-bucket"},
		},
		{
			name:        "Compute global network",
			raw:         "//compute.googleapis.com/projects/my-project/global/networks/my-net",
			wantService: "compute.googleapis.com",
			wantProject: "my-project",
			wantType:    "networks",
			wantID:      "my-net",
			wantSegs:    []string{"global", "networks", "my-net"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParseCAIName(tc.raw)
			if err != nil {
				t.Fatalf("ParseCAIName(%q) unexpected error: %v", tc.raw, err)
			}
			if p.Service != tc.wantService {
				t.Errorf("Service = %q, want %q", p.Service, tc.wantService)
			}
			if p.Project != tc.wantProject || p.ProjectIsNum != tc.wantIsNum {
				t.Errorf("Project = (%q, num=%v), want (%q, num=%v)", p.Project, p.ProjectIsNum, tc.wantProject, tc.wantIsNum)
			}
			if p.Location != tc.wantLocation {
				t.Errorf("Location = %q, want %q", p.Location, tc.wantLocation)
			}
			if p.ResourceType != tc.wantType || p.ResourceID != tc.wantID {
				t.Errorf("Type/ID = (%q, %q), want (%q, %q)", p.ResourceType, p.ResourceID, tc.wantType, tc.wantID)
			}
			if p.Revision != tc.wantRev {
				t.Errorf("Revision = %q, want %q", p.Revision, tc.wantRev)
			}
			if !reflect.DeepEqual(p.CanonicalSegments, tc.wantSegs) {
				t.Errorf("CanonicalSegments = %v, want %v", p.CanonicalSegments, tc.wantSegs)
			}
		})
	}
}

func TestParseCAIName_InvalidFormats(t *testing.T) {
	invalid := []string{
		"",
		"storage.googleapis.com/my-bucket",
		"https://storage.googleapis.com/my-bucket",
		"//googleapis.com/my-bucket",
		"//Storage.googleapis.com/my-bucket",
		"//storage.example.com/my-bucket",
		"//storage.googleapis.com/",
		"//storage.googleapis.com/projects//buckets/b",
		"//storage.googleapis.com/projects/../buckets/b",
		"//storage.googleapis.com/my-bucket?alt=json",
		"//pubsub.googleapis.com/projects/p/schemas/s@",
		"//pubsub.googleapis.com/projects/p/schemas/@rev1",
		"//pubsub.googleapis.com/projects/p/schemas/s@r1@r2",
		"//pubsub.googleapis.com/projects/p/schemas/s@rev1/extra",
		"//storage.googleapis.com/my bucket",
	}
	for _, raw := range invalid {
		t.Run(raw, func(t *testing.T) {
			if _, err := ParseCAIName(raw); err == nil {
				t.Errorf("ParseCAIName(%q) succeeded, want error", raw)
			}
		})
	}
}

func TestCrossCheckCAIName_Outcomes(t *testing.T) {
	bucketObj := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
	bucketRead := &CapturedGCPRead{
		Protocol:   "http",
		Method:     "GET",
		URL:        "https://storage.googleapis.com/storage/v1/b/my-bucket?alt=json",
		StatusCode: http.StatusOK,
		Body:       `{"name":"my-bucket","projectNumber":"123456789012"}`,
	}

	t.Run("exact GCS bucket MATCH", func(t *testing.T) {
		res := CrossCheckCAIName("//storage.googleapis.com/my-bucket", bucketObj, "my-project", []CapturedGCPRead{*bucketRead}, nil, bucketRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("wrong bucket ID MISMATCH", func(t *testing.T) {
		res := CrossCheckCAIName("//storage.googleapis.com/other-bucket", bucketObj, "my-project", []CapturedGCPRead{*bucketRead}, nil, bucketRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("wrong service host MISMATCH", func(t *testing.T) {
		res := CrossCheckCAIName("//pubsub.googleapis.com/projects/my-project/topics/my-bucket", bucketObj, "my-project", []CapturedGCPRead{*bucketRead}, nil, bucketRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("numeric projectNumber verified MATCH against live response", func(t *testing.T) {
		dsObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "my-ds")
		dsRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds",
			StatusCode: http.StatusOK,
			Body:       `{"projectNumber":"123456789012"}`,
		}
		res := CrossCheckCAIName("//bigquery.googleapis.com/projects/123456789012/datasets/my_ds", dsObj, "my-project", []CapturedGCPRead{*dsRead}, nil, dsRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("numeric projectNumber MISMATCH against live response", func(t *testing.T) {
		dsObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "my-ds")
		dsRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds",
			StatusCode: http.StatusOK,
			Body:       `{"projectNumber":"999999999999"}`,
		}
		res := CrossCheckCAIName("//bigquery.googleapis.com/projects/123456789012/datasets/my_ds", dsObj, "my-project", []CapturedGCPRead{*dsRead}, nil, dsRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("project ID vs numeric projectNumber offline yields UNVERIFIED_PROJECT_NUMBER", func(t *testing.T) {
		topicObj := makeUnstructured("pubsub.cnrm.cloud.google.com/v1beta1", "PubSubTopic", "default", "my-topic")
		topicRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://pubsub.googleapis.com/v1/projects/my-project/topics/my-topic",
			StatusCode: http.StatusOK,
			Body:       `{"name":"projects/my-project/topics/my-topic"}`,
		}
		res := CrossCheckCAIName("//pubsub.googleapis.com/projects/123456789012/topics/my-topic", topicObj, "my-project", []CapturedGCPRead{*topicRead}, nil, topicRead)
		if res.Status != CAICheckUnverifiedProjectNumber {
			t.Fatalf("Status = %s (%s), want UNVERIFIED_PROJECT_NUMBER", res.Status, res.Message)
		}
	})

	t.Run("gRPC GetCluster target MATCH", func(t *testing.T) {
		clObj := makeUnstructured("bigtable.cnrm.cloud.google.com/v1alpha1", "BigtableCluster", "default", "my-cluster")
		clRead := &CapturedGCPRead{
			Protocol:    "grpc",
			Method:      "GRPC",
			URL:         "/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
			RequestBody: `{"name":"projects/my-project/instances/my-inst/clusters/my-cluster"}`,
			StatusCode:  http.StatusOK,
		}
		res := CrossCheckCAIName("//bigtableadmin.googleapis.com/projects/my-project/instances/my-inst/clusters/my-cluster", clObj, "my-project", []CapturedGCPRead{*clRead}, nil, clRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("invalid CAI returns INVALID", func(t *testing.T) {
		res := CrossCheckCAIName("bad-cai", bucketObj, "my-project", nil, nil, nil)
		if res.Status != CAICheckInvalid {
			t.Fatalf("Status = %s, want INVALID", res.Status)
		}
	})

	t.Run("BigtableCluster nested parent mismatch returns MISMATCH", func(t *testing.T) {
		clObj := makeUnstructured("bigtable.cnrm.cloud.google.com/v1alpha1", "BigtableCluster", "default", "c1")
		clRead := &CapturedGCPRead{
			Protocol:    "grpc",
			Method:      "GRPC",
			URL:         "/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
			RequestBody: `{"name":"projects/my-project/instances/staging-inst/clusters/c1"}`,
			StatusCode:  http.StatusOK,
		}
		res := CrossCheckCAIName("//bigtableadmin.googleapis.com/projects/my-project/instances/prod-inst/clusters/c1", clObj, "my-project", []CapturedGCPRead{*clRead}, nil, clRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("BigtableCluster nested parent mismatch with numeric projectNumber returns MISMATCH (not UNVERIFIED_PROJECT_NUMBER)", func(t *testing.T) {
		clObj := makeUnstructured("bigtable.cnrm.cloud.google.com/v1alpha1", "BigtableCluster", "default", "c1")
		clRead := &CapturedGCPRead{
			Protocol:    "grpc",
			Method:      "GRPC",
			URL:         "/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
			RequestBody: `{"name":"projects/my-project/instances/staging-inst/clusters/c1"}`,
			StatusCode:  http.StatusOK,
		}
		res := CrossCheckCAIName("//bigtableadmin.googleapis.com/projects/123456789012/instances/prod-inst/clusters/c1", clObj, "my-project", []CapturedGCPRead{*clRead}, nil, clRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("BigQueryTable nested parent mismatch returns MISMATCH", func(t *testing.T) {
		tblObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryTable", "default", "t1")
		tblRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/ds-b/tables/t1",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//bigquery.googleapis.com/projects/my-project/datasets/ds-a/tables/t1", tblObj, "my-project", []CapturedGCPRead{*tblRead}, nil, tblRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("BigQueryTable nested parent exact match returns MATCH", func(t *testing.T) {
		tblObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryTable", "default", "t1")
		tblRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/ds-a/tables/t1",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//bigquery.googleapis.com/projects/my-project/datasets/ds-a/tables/t1", tblObj, "my-project", []CapturedGCPRead{*tblRead}, nil, tblRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("IAMServiceAccount email exact match returns MATCH", func(t *testing.T) {
		saObj := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", "IAMServiceAccount", "default", "sa")
		saRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://iam.googleapis.com/v1/projects/p/serviceAccounts/sa@p.iam.gserviceaccount.com",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//iam.googleapis.com/projects/p/serviceAccounts/sa@p.iam.gserviceaccount.com", saObj, "p", []CapturedGCPRead{*saRead}, nil, saRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("IAMServiceAccountKey parent email mismatch returns MISMATCH", func(t *testing.T) {
		keyObj := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", "IAMServiceAccountKey", "default", "k1")
		keyRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://iam.googleapis.com/v1/projects/p/serviceAccounts/sa2@p.iam.gserviceaccount.com/keys/k1",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//iam.googleapis.com/projects/p/serviceAccounts/sa1@p.iam.gserviceaccount.com/keys/k1", keyObj, "p", []CapturedGCPRead{*keyRead}, nil, keyRead)
		if res.Status != CAICheckMismatch {
			t.Fatalf("Status = %s (%s), want MISMATCH", res.Status, res.Message)
		}
	})

	t.Run("Compute global network match returns MATCH", func(t *testing.T) {
		netObj := makeUnstructured("compute.cnrm.cloud.google.com/v1beta1", "ComputeNetwork", "default", "my-net")
		netRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://compute.googleapis.com/compute/v1/projects/p/global/networks/my-net",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//compute.googleapis.com/projects/p/global/networks/my-net", netObj, "p", []CapturedGCPRead{*netRead}, nil, netRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("GKE locations vs zones alias match returns MATCH", func(t *testing.T) {
		gkeObj := makeUnstructured("container.cnrm.cloud.google.com/v1beta1", "ContainerCluster", "default", "c1")
		gkeRead := &CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://container.googleapis.com/v1/projects/p/zones/us-central1-a/clusters/c1",
			StatusCode: http.StatusOK,
		}
		res := CrossCheckCAIName("//container.googleapis.com/projects/p/locations/us-central1-a/clusters/c1", gkeObj, "p", []CapturedGCPRead{*gkeRead}, nil, gkeRead)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("manifest-only fallback for nested BigtableCluster matches without false parent mismatch", func(t *testing.T) {
		clObj := makeUnstructured("bigtable.cnrm.cloud.google.com/v1alpha1", "BigtableCluster", "default", "my-cluster")
		res := CrossCheckCAIName("//bigtableadmin.googleapis.com/projects/my-project/instances/prod-inst/clusters/my-cluster", clObj, "my-project", nil, nil, nil)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH", res.Status, res.Message)
		}
	})

	t.Run("auxiliary CRM-only read does not pollute StorageBucket CAI check", func(t *testing.T) {
		crmRead := CapturedGCPRead{
			Protocol:   "http",
			Method:     "GET",
			URL:        "https://cloudresourcemanager.googleapis.com/v1/projects/my-project",
			StatusCode: http.StatusOK,
			Body:       `{"projectId":"my-project"}`,
		}
		res := CrossCheckCAIName("//storage.googleapis.com/my-bucket", bucketObj, "my-project", []CapturedGCPRead{crmRead}, nil, nil)
		if res.Status != CAICheckMatch {
			t.Fatalf("Status = %s (%s), want MATCH via manifest fallback", res.Status, res.Message)
		}
	})
}

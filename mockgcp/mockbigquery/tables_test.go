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

package mockbigquery

import (
	"context"
	"strconv"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockProjectStore struct {
	projectsByID map[string]*projects.ProjectData
}

func (m *mockProjectStore) GetProject(projectName *projects.ProjectName) (*projects.ProjectData, error) {
	return m.GetProjectByIDOrNumber(projectName.OriginalValue)
}

func (m *mockProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectID]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (m *mockProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	for _, p := range m.projectsByID {
		if strconv.FormatInt(p.Number, 10) == projectNumberAsString {
			return p, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectIDOrNumber]; ok {
		return p, nil
	}
	return m.GetProjectByNumber(projectIDOrNumber)
}

func TestTablesServer_BigtableOptionsCRUDAndPatch(t *testing.T) {
	ctx := context.Background()
	store := storage.NewInMemoryStorage()
	env := &common.MockEnvironment{
		Projects: &mockProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"test-project": {
					ID:     "test-project",
					Number: 1234567890,
				},
			},
		},
	}
	svc := New(env, store).(*MockService)
	datasets := &datasetsServer{MockService: svc}
	tables := &tablesServer{MockService: svc}

	_, err := datasets.InsertDataset(ctx, &pb.InsertDatasetRequest{
		ProjectId: PtrTo("test-project"),
		Dataset: &pb.Dataset{
			DatasetReference: &pb.DatasetReference{
				ProjectId: PtrTo("test-project"),
				DatasetId: PtrTo("test-dataset"),
			},
			Location: PtrTo("us-central1"),
		},
	})
	if err != nil {
		t.Fatalf("InsertDataset failed: %v", err)
	}

	inserted, err := tables.InsertTable(ctx, &pb.InsertTableRequest{
		ProjectId: PtrTo("test-project"),
		DatasetId: PtrTo("test-dataset"),
		Table: &pb.Table{
			TableReference: &pb.TableReference{
				ProjectId: PtrTo("test-project"),
				DatasetId: PtrTo("test-dataset"),
				TableId:   PtrTo("bt-table"),
			},
			ExternalDataConfiguration: &pb.ExternalDataConfiguration{
				Autodetect:   PtrTo(false),
				SourceFormat: PtrTo("BIGTABLE"),
				SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
				BigtableOptions: &pb.BigtableOptions{
					ReadRowkeyAsString:              PtrTo(true),
					IgnoreUnspecifiedColumnFamilies: PtrTo(true),
					OutputColumnFamiliesAsJson:      PtrTo(false),
					ColumnFamilies: []*pb.BigtableColumnFamily{
						{
							FamilyId:       PtrTo("family1"),
							Type:           PtrTo("JSON"),
							Encoding:       PtrTo("PROTO_BINARY"),
							OnlyReadLatest: PtrTo(true),
							ProtoConfig: &pb.BigtableProtoConfig{
								SchemaBundleId:   PtrTo("bundle1"),
								ProtoMessageName: PtrTo("pkg.Msg1"),
							},
							Columns: []*pb.BigtableColumn{
								{
									QualifierEncoded: []byte("col1"),
									FieldName:        PtrTo("col_one"),
									OnlyReadLatest:   PtrTo(false),
								},
							},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("InsertTable failed: %v", err)
	}
	if inserted.GetType() != "EXTERNAL" {
		t.Errorf("inserted.Type = %q, want EXTERNAL", inserted.GetType())
	}
	gotFields := inserted.GetSchema().GetFields()
	if len(gotFields) != 2 {
		t.Fatalf("inserted.Schema.Fields len = %d, want 2 (rowkey + family1)", len(gotFields))
	}
	if gotFields[0].GetName() != "rowkey" || gotFields[0].GetType() != "STRING" {
		t.Errorf("rowkey field = (%q, %q), want (rowkey, STRING)", gotFields[0].GetName(), gotFields[0].GetType())
	}
	if gotFields[1].GetName() != "family1" || gotFields[1].GetType() != "RECORD" || len(gotFields[1].GetFields()) != 2 {
		t.Errorf("family1 field = (%q, %q, len=%d), want (family1, RECORD, 2)", gotFields[1].GetName(), gotFields[1].GetType(), len(gotFields[1].GetFields()))
	}

	got, err := tables.GetTable(ctx, &pb.GetTableRequest{
		ProjectId: PtrTo("test-project"),
		DatasetId: PtrTo("test-dataset"),
		TableId:   PtrTo("bt-table"),
	})
	if err != nil {
		t.Fatalf("GetTable failed: %v", err)
	}
	if !got.GetExternalDataConfiguration().GetBigtableOptions().GetReadRowkeyAsString() {
		t.Errorf("GetTable BigtableOptions.ReadRowkeyAsString = false, want true")
	}
	if got.GetExternalDataConfiguration().GetBigtableOptions().GetColumnFamilies()[0].GetProtoConfig().GetSchemaBundleId() != "bundle1" {
		t.Errorf("GetTable SchemaBundleId mismatch")
	}

	// Patch without ExternalDataConfiguration preserves existing ExternalDataConfiguration.
	patchedDesc, err := tables.PatchTable(ctx, &pb.PatchTableRequest{
		ProjectId: PtrTo("test-project"),
		DatasetId: PtrTo("test-dataset"),
		TableId:   PtrTo("bt-table"),
		Table: &pb.Table{
			Description: PtrTo("updated description"),
		},
	})
	if err != nil {
		t.Fatalf("PatchTable (description only) failed: %v", err)
	}
	if patchedDesc.GetExternalDataConfiguration().GetBigtableOptions() == nil {
		t.Fatalf("PatchTable dropped existing ExternalDataConfiguration.BigtableOptions")
	}

	// Patch with new ExternalDataConfiguration updates BigtableOptions.
	patchedOpts, err := tables.PatchTable(ctx, &pb.PatchTableRequest{
		ProjectId: PtrTo("test-project"),
		DatasetId: PtrTo("test-dataset"),
		TableId:   PtrTo("bt-table"),
		Table: &pb.Table{
			ExternalDataConfiguration: &pb.ExternalDataConfiguration{
				Autodetect:   PtrTo(false),
				SourceFormat: PtrTo("BIGTABLE"),
				SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
				BigtableOptions: &pb.BigtableOptions{
					ReadRowkeyAsString:         PtrTo(false),
					OutputColumnFamiliesAsJson: PtrTo(true),
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("PatchTable (bigtableOptions) failed: %v", err)
	}
	if patchedOpts.GetExternalDataConfiguration().GetBigtableOptions().GetReadRowkeyAsString() {
		t.Errorf("PatchTable ReadRowkeyAsString = true, want false")
	}
	if !patchedOpts.GetExternalDataConfiguration().GetBigtableOptions().GetOutputColumnFamiliesAsJson() {
		t.Errorf("PatchTable OutputColumnFamiliesAsJson = false, want true")
	}
}

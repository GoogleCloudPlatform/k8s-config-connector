// Copyright 2024 Google LLC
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
	"net/http"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/golang/protobuf/ptypes/empty"
)

type tablesServer struct {
	*MockService
	pb.UnimplementedTablesServerServer
}

func (s *tablesServer) PatchTable(ctx context.Context, req *pb.PatchTableRequest) (*pb.Table, error) {
	name, err := s.buildTableName(req.GetProjectId(), req.GetDatasetId(), req.GetTableId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Table{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()

	updated := proto.CloneOf(existing)
	updated.LastModifiedTime = PtrTo(uint64(now.UnixMilli()))

	updated.FriendlyName = req.GetTable().FriendlyName
	updated.Description = req.GetTable().Description
	updated.Schema = req.GetTable().Schema
	if req.GetTable().GetExternalDataConfiguration() != nil {
		updated.ExternalDataConfiguration = req.GetTable().ExternalDataConfiguration
	}
	if updated.GetExternalDataConfiguration() != nil {
		updated.RequirePartitionFilter = PtrTo(req.GetTable().GetRequirePartitionFilter())
	}
	if req.GetTable().GetEncryptionConfiguration() != nil {
		if err := validateEncryptionTransition(existing, req.GetTable()); err != nil {
			return nil, err
		}
		updated.EncryptionConfiguration = req.GetTable().EncryptionConfiguration
	}

	updated.Etag = PtrTo(computeEtag(updated))

	s.normalizeTable(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, err
}

func (s *tablesServer) GetTable(ctx context.Context, req *pb.GetTableRequest) (*pb.Table, error) {
	name, err := s.buildTableName(req.GetProjectId(), req.GetDatasetId(), req.GetTableId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Table{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Table %s:%s.%s", name.Project.ID, name.DatasetID, name.TableID)
		}
		return nil, err
	}

	s.normalizeTable(obj)

	return obj, nil
}

func (s *tablesServer) ListTables(ctx context.Context, req *pb.ListTablesRequest) (*pb.TableList, error) {
	datasetName, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}
	if err := s.storage.Get(ctx, datasetName.String(), &pb.Dataset{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Dataset %s:%s", datasetName.Project.ID, datasetName.DatasetID)
		}
		return nil, err
	}

	resp := &pb.TableList{
		Kind: PtrTo("bigquery#tableList"),
	}
	var totalItems int32
	maxResults := req.GetMaxResults()
	prefix := datasetName.String() + "/tables/"
	if err := s.storage.List(ctx, (&pb.Table{}).ProtoReflect().Descriptor(), storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		table := obj.(*pb.Table)
		totalItems++
		if maxResults > 0 && int32(len(resp.Tables)) >= maxResults {
			return nil
		}
		resp.Tables = append(resp.Tables, &pb.TableListTables{
			Clustering:             table.Clustering,
			CreationTime:           table.CreationTime,
			ExpirationTime:         table.ExpirationTime,
			FriendlyName:           table.FriendlyName,
			Id:                     table.Id,
			Kind:                   PtrTo("bigquery#table"),
			Labels:                 table.Labels,
			RangePartitioning:      table.RangePartitioning,
			RequirePartitionFilter: table.RequirePartitionFilter,
			TableReference:         table.TableReference,
			TimePartitioning:       table.TimePartitioning,
			Type:                   table.Type,
		})
		return nil
	}); err != nil {
		return nil, err
	}

	resp.TotalItems = PtrTo(totalItems)
	resp.Etag = PtrTo(computeEtag(resp))
	return resp, nil
}

func (s *tablesServer) InsertTable(ctx context.Context, req *pb.InsertTableRequest) (*pb.Table, error) {
	name, err := s.buildTableName(req.GetProjectId(), req.GetDatasetId(), req.GetTable().GetTableReference().GetTableId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.GetTable())

	datasetServer := &datasetsServer{MockService: s.MockService}
	datasetName, err := datasetServer.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}
	dataset := &pb.Dataset{}
	if err := s.storage.Get(ctx, datasetName.String(), dataset); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Dataset %s:%s", name.Project.ID, name.DatasetID)
		}
		return nil, err
	}

	if dataset.DefaultEncryptionConfiguration != nil && obj.EncryptionConfiguration == nil {
		obj.EncryptionConfiguration = dataset.DefaultEncryptionConfiguration
	}

	if obj.TableReference == nil {
		obj.TableReference = &pb.TableReference{}
	}
	if obj.GetTableReference().GetProjectId() == "" {
		obj.TableReference.ProjectId = req.ProjectId
	}
	obj.CreationTime = PtrTo(now.UnixMilli())
	obj.LastModifiedTime = PtrTo(uint64(now.UnixMilli()))
	obj.Id = PtrTo(obj.GetTableReference().GetProjectId() + ":" + obj.GetTableReference().GetTableId())
	obj.Kind = PtrTo("bigquery#table")

	if obj.TimePartitioning != nil {
		col := pb.PartitionedColumn{Field: obj.TimePartitioning.Field}
		obj.PartitionDefinition = &pb.PartitioningDefinition{PartitionedColumn: []*pb.PartitionedColumn{&col}}
	}
	if obj.Location == nil {
		obj.Location = PtrTo("us-central1")
	}

	if obj.GetExternalDataConfiguration() != nil {
		obj.Type = PtrTo("EXTERNAL")
	} else if obj.GetView() != nil {
		obj.Type = PtrTo("VIEW")
	} else {
		obj.Type = PtrTo("TABLE")
	}

	if obj.NumActiveLogicalBytes == nil {
		obj.NumActiveLogicalBytes = PtrTo(int64(0))
	}
	if obj.NumBytes == nil {
		obj.NumBytes = PtrTo(int64(0))
	}
	if obj.NumLongTermBytes == nil {
		obj.NumLongTermBytes = PtrTo(int64(0))
	}
	if obj.NumLongTermLogicalBytes == nil {
		obj.NumLongTermLogicalBytes = PtrTo(int64(0))
	}
	if obj.NumRows == nil {
		obj.NumRows = PtrTo(uint64(0))
	}
	if obj.NumTotalLogicalBytes == nil {
		obj.NumTotalLogicalBytes = PtrTo(int64(0))
	}

	if obj.GetExternalDataConfiguration() != nil {
		if obj.RequirePartitionFilter == nil {
			obj.RequirePartitionFilter = PtrTo(false)
		}

		if obj.Schema == nil {
			if obj.GetExternalDataConfiguration().GetSourceFormat() == "BIGTABLE" {
				obj.Schema = buildBigtableTableSchema(obj.GetExternalDataConfiguration().GetBigtableOptions())
			} else if obj.GetExternalDataConfiguration().GetAutodetect() {
				obj.Schema = &pb.TableSchema{}
				sourceURI := ""
				if len(obj.GetExternalDataConfiguration().SourceUris) == 1 {
					sourceURI = obj.GetExternalDataConfiguration().SourceUris[0]
				}
				switch sourceURI {
				case "gs://cloud-samples-data/bigquery/us-states/us-states-by-date.csv":
					obj.Schema.Fields = []*pb.TableFieldSchema{
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("name"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("post_abbr"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("date"),
							Type: PtrTo("DATE"),
						},
					}
				case "gs://cloud-samples-data/bigquery/us-states/us-states.avro":
					obj.Schema.Fields = []*pb.TableFieldSchema{
						{
							Mode:        PtrTo("REQUIRED"),
							Name:        PtrTo("name"),
							Type:        PtrTo("STRING"),
							Description: PtrTo("The common name of the state."),
						},
						{
							Mode:        PtrTo("REQUIRED"),
							Name:        PtrTo("post_abbr"),
							Type:        PtrTo("STRING"),
							Description: PtrTo("The postal code abbreviation of the state."),
						},
					}
				case "gs://cloud-samples-data/bigquery/us-states/us-states.parquet":
					obj.Schema.Fields = []*pb.TableFieldSchema{
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("name"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("post_abbr"),
							Type: PtrTo("STRING"),
						},
					}
				default:
					// Schema for "gs://gcp-public-data-landsat/LC08/01/044/034/LC08_L1GT_044034_20130330_20170310_01_T2/LC08_L1GT_044034_20130330_20170310_01_T2_ANG.txt"
					obj.Schema.Fields = []*pb.TableFieldSchema{
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_0"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_1"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_2"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_3"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_4"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_5"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_6"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_7"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_8"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_9"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_10"),
							Type: PtrTo("STRING"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_11"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("int64_field_12"),
							Type: PtrTo("INTEGER"),
						},
						{
							Mode: PtrTo("NULLABLE"),
							Name: PtrTo("string_field_13"),
							Type: PtrTo("STRING"),
						},
					}
				}
			}
		}
	}
	if obj.GetView() != nil {
		if strings.HasPrefix(ValueOf(obj.View.Query), "SELECT distinct dt, user_id FROM") {
			obj.Schema = &pb.TableSchema{}
			obj.Schema.Fields = []*pb.TableFieldSchema{
				{
					Mode: PtrTo("NULLABLE"),
					Name: PtrTo("dt"),
					Type: PtrTo("DATE"),
				},
				{
					Mode: PtrTo("NULLABLE"),
					Name: PtrTo("user_id"),
					Type: PtrTo("STRING"),
				},
			}
		}
	}
	if obj.MaterializedView != nil {
		obj.Type = PtrTo("MATERIALIZED_VIEW")
		obj.MaterializedView.LastRefreshTime = PtrTo(now.UnixMilli())
		obj.MaterializedViewStatus = &pb.MaterializedViewStatus{
			RefreshWatermark: timestamppb.New(now),
		}
		if obj.Schema == nil {
			obj.Schema = &pb.TableSchema{}
			// TODO: Find a way to convert sql string query to actual object instead of hardcoding.
			// schema of the query in bigquerytable-view test case
			obj.Schema.Fields = []*pb.TableFieldSchema{
				{
					Mode: PtrTo("NULLABLE"),
					Name: PtrTo("dt"),
					Type: PtrTo("DATE"),
				},
				{
					Mode: PtrTo("NULLABLE"),
					Name: PtrTo("user_id"),
					Type: PtrTo("STRING"),
				},
			}
		}
	}

	obj.SelfLink = PtrTo("https://bigquery.googleapis.com/bigquery/v2/" + name.String())

	obj.Etag = PtrTo(computeEtag(obj))

	s.normalizeTable(obj)

	ret := proto.CloneOf(obj)

	// TimePartitioning.RequirePartitionFilter is not returned in the POST response,
	// but will be returned after the table is created.
	if obj.RequirePartitionFilter != nil && obj.TimePartitioning != nil {
		obj.TimePartitioning.RequirePartitionFilter = obj.RequirePartitionFilter
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, status.Errorf(codes.Internal, "error creating Table: %v", err)
	}

	// Return value has empty schema populated, even though other methods do not
	if ret.Schema == nil {
		ret.Schema = &pb.TableSchema{}
	}
	return ret, nil
}

func (s *tablesServer) UpdateTable(ctx context.Context, req *pb.UpdateTableRequest) (*pb.Table, error) {
	name, err := s.buildTableName(req.GetProjectId(), req.GetDatasetId(), req.GetTableId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Table{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()

	updated := proto.CloneOf(existing)
	updated.LastModifiedTime = PtrTo(uint64(now.UnixMilli()))
	updated.Description = req.GetTable().Description
	updated.FriendlyName = req.GetTable().FriendlyName
	if req.GetTable().GetSchema() != nil && len(req.GetTable().GetSchema().GetFields()) > 0 {
		updated.Schema = req.GetTable().GetSchema()
	}
	if updated.GetExternalDataConfiguration() != nil {
		updated.RequirePartitionFilter = PtrTo(req.GetTable().GetRequirePartitionFilter())
		updated.ExternalDataConfiguration = req.GetTable().ExternalDataConfiguration
	}
	updated.ExpirationTime = req.GetTable().ExpirationTime

	if err := validateEncryptionTransition(existing, req.GetTable()); err != nil {
		return nil, err
	}
	updated.EncryptionConfiguration = req.GetTable().EncryptionConfiguration

	updated.Etag = PtrTo(computeEtag(updated))
	updated.Labels = req.GetTable().Labels

	updated.TableConstraints = req.GetTable().TableConstraints

	updated.View = req.GetTable().View

	if req.GetTable().View != nil {
		if strings.HasPrefix(ValueOf(req.GetTable().View.Query), "SELECT distinct dt, user_id, guid FROM") {
			if len(req.GetTable().GetSchema().GetFields()) < 3 {
				updated.Schema = &pb.TableSchema{}
				updated.Schema.Fields = []*pb.TableFieldSchema{
					{
						Mode: PtrTo("NULLABLE"),
						Name: PtrTo("dt"),
						Type: PtrTo("DATE"),
					},
					{
						Mode: PtrTo("NULLABLE"),
						Name: PtrTo("user_id"),
						Type: PtrTo("STRING"),
					},
					{
						Mode: PtrTo("NULLABLE"),
						Name: PtrTo("guid"),
						Type: PtrTo("STRING"),
					},
				}
			}
		}
	}

	s.normalizeTable(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, err
}

func (s *tablesServer) DeleteTable(ctx context.Context, req *pb.DeleteTableRequest) (*empty.Empty, error) {
	name, err := s.buildTableName(req.GetProjectId(), req.GetDatasetId(), req.GetTableId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Table{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	httpmux.SetStatusCode(ctx, http.StatusNoContent)

	return &empty.Empty{}, nil
}

type tableName struct {
	Project   *projects.ProjectData
	DatasetID string
	TableID   string
}

func (n *tableName) String() string {
	return "projects/" + n.Project.ID + "/datasets/" + n.DatasetID + "/tables/" + n.TableID
}

// parseTableName parses a string into a tableName.
// The expected form is projects/<projectID>/datasets/<DatasetID>/tables/<TableID> --> TODO
func (s *MockService) parseTableName(name string) (*tableName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "datasets" && tokens[4] == "tables" {
		return s.buildTableName(tokens[1], tokens[3], tokens[5])
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

func (s *MockService) buildTableName(projectName string, datasetID string, tableID string) (*tableName, error) {
	project, err := s.Projects.GetProjectByID(projectName)
	if err != nil {
		return nil, err
	}

	name := &tableName{
		Project:   project,
		DatasetID: datasetID,
		TableID:   tableID,
	}

	return name, nil
}

func (s *tablesServer) normalizeTable(table *pb.Table) {
	if table.Schema != nil {
		for _, field := range table.Schema.Fields {
			s.normalizeTableField(field)
		}
	}
}

func (s *tablesServer) normalizeTableField(field *pb.TableFieldSchema) {
	if field.PolicyTags != nil && len(field.PolicyTags.Names) == 0 {
		field.PolicyTags = nil
	}
	for _, subField := range field.Fields {
		s.normalizeTableField(subField)
	}
}

func validateEncryptionTransition(existing, desired *pb.Table) error {
	existingKms := existing.GetEncryptionConfiguration().GetKmsKeyName()
	desiredKms := desired.GetEncryptionConfiguration().GetKmsKeyName()
	if (existingKms == "" && desiredKms != "") || (existingKms != "" && desiredKms == "") {
		return status.Errorf(codes.InvalidArgument, "Changing from Default to Cloud KMS encryption key and back must be done via table.copy job. https://cloud.google.com/bigquery/docs/customer-managed-encryption#change_to_kms")
	}
	return nil
}

func buildBigtableTableSchema(opts *pb.BigtableOptions) *pb.TableSchema {
	rowkeyType := "BYTES"
	if opts.GetReadRowkeyAsString() {
		rowkeyType = "STRING"
	}
	fields := []*pb.TableFieldSchema{
		{
			Mode: PtrTo("NULLABLE"),
			Name: PtrTo("rowkey"),
			Type: PtrTo(rowkeyType),
		},
	}

	for _, cf := range opts.GetColumnFamilies() {
		if opts.GetOutputColumnFamiliesAsJson() {
			fields = append(fields, &pb.TableFieldSchema{
				Mode: PtrTo("NULLABLE"),
				Name: PtrTo(cf.GetFamilyId()),
				Type: PtrTo("JSON"),
			})
			continue
		}

		cfType := cf.GetType()
		if cfType == "" {
			cfType = "BYTES"
		}
		cfCellMode := "REPEATED"
		if cf.GetOnlyReadLatest() {
			cfCellMode = "NULLABLE"
		}

		familyFields := []*pb.TableFieldSchema{
			{
				Mode: PtrTo("REPEATED"),
				Name: PtrTo("column"),
				Type: PtrTo("RECORD"),
				Fields: []*pb.TableFieldSchema{
					{
						Mode: PtrTo("NULLABLE"),
						Name: PtrTo("name"),
						Type: PtrTo("STRING"),
					},
					{
						Mode: PtrTo(cfCellMode),
						Name: PtrTo("cell"),
						Type: PtrTo("RECORD"),
						Fields: []*pb.TableFieldSchema{
							{
								Mode: PtrTo("NULLABLE"),
								Name: PtrTo("timestamp"),
								Type: PtrTo("TIMESTAMP"),
							},
							{
								Mode: PtrTo("NULLABLE"),
								Name: PtrTo("value"),
								Type: PtrTo(cfType),
							},
						},
					},
				},
			},
		}

		for _, col := range cf.GetColumns() {
			colName := col.GetFieldName()
			if colName == "" {
				colName = col.GetQualifierString()
			}
			if colName == "" {
				colName = string(col.GetQualifierEncoded())
			}
			colType := col.GetType()
			if colType == "" {
				colType = cfType
			}
			colOnlyReadLatest := cf.GetOnlyReadLatest()
			if col.OnlyReadLatest != nil {
				colOnlyReadLatest = col.GetOnlyReadLatest()
			}
			colCellMode := "REPEATED"
			if colOnlyReadLatest {
				colCellMode = "NULLABLE"
			}
			familyFields = append(familyFields, &pb.TableFieldSchema{
				Mode: PtrTo("NULLABLE"),
				Name: PtrTo(colName),
				Type: PtrTo("RECORD"),
				Fields: []*pb.TableFieldSchema{
					{
						Mode: PtrTo(colCellMode),
						Name: PtrTo("cell"),
						Type: PtrTo("RECORD"),
						Fields: []*pb.TableFieldSchema{
							{
								Mode: PtrTo("NULLABLE"),
								Name: PtrTo("timestamp"),
								Type: PtrTo("TIMESTAMP"),
							},
							{
								Mode: PtrTo("NULLABLE"),
								Name: PtrTo("value"),
								Type: PtrTo(colType),
							},
						},
					},
				},
			})
		}

		fields = append(fields, &pb.TableFieldSchema{
			Mode:   PtrTo("NULLABLE"),
			Name:   PtrTo(cf.GetFamilyId()),
			Type:   PtrTo("RECORD"),
			Fields: familyFields,
		})
	}

	return &pb.TableSchema{Fields: fields}
}

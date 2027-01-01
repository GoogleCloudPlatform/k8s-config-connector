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

// +tool:fuzz-gen
// proto.message: google.cloud.bigquery.v2.Table
// api.group: bigquery.cnrm.cloud.google.com

package bigquery

import (
	api "google.golang.org/api/bigquery/v2"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(bigqueryTableFuzzer())
}

func bigqueryTableFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.Table{},
		BigQueryTableSpec_FromProto, BigQueryTableSpec_ToProto,
		BigQueryTableStatus_FromProto, BigQueryTableStatus_ToProto,
	)

	// Field Comparison & Mapping Status:
	// KRM Spec Fields:
	// - clustering: Maps to .Clustering.Fields
	// - description: Maps to .Description
	// - encryptionConfiguration: Maps to .EncryptionConfiguration
	// - expirationTime: Maps to .ExpirationTime
	// - externalDataConfiguration: Maps to .ExternalDataConfiguration
	// - friendlyName: Maps to .FriendlyName
	// - labels: Maps to .Labels
	// - materializedView: Maps to .MaterializedView
	// - maxStaleness: Maps to .MaxStaleness
	// - rangePartitioning: Maps to .RangePartitioning
	// - requirePartitionFilter: Maps to .RequirePartitionFilter
	// - schema: Maps to .Schema (JSON encoded string representation)
	// - tableConstraints: Maps to .TableConstraints
	// - timePartitioning: Maps to .TimePartitioning
	// - view: Maps to .View
	// - datasetRef: Parent reference (KCC hierarchical identity field, not part of Table body)
	// - resourceID: Resource identity (KCC identity field, not part of Table body)

	// Spec fields
	f.SpecField(".Clustering")
	f.SpecField(".Clustering.Fields")
	f.SpecField(".Description")
	f.SpecField(".EncryptionConfiguration")
	f.SpecField(".EncryptionConfiguration.KmsKeyName")
	f.SpecField(".ExpirationTime")
	f.SpecField(".FriendlyName")
	f.SpecField(".Labels")
	f.SpecField(".MaterializedView")
	f.SpecField(".MaterializedView.AllowNonIncrementalDefinition")
	f.SpecField(".MaterializedView.EnableRefresh")
	f.SpecField(".MaterializedView.Query")
	f.SpecField(".MaterializedView.RefreshIntervalMs")
	f.SpecField(".MaxStaleness")
	f.SpecField(".RangePartitioning")
	f.SpecField(".RangePartitioning.Field")
	f.SpecField(".RangePartitioning.Range")
	f.SpecField(".RangePartitioning.Range.End")
	f.SpecField(".RangePartitioning.Range.Interval")
	f.SpecField(".RangePartitioning.Range.Start")
	f.SpecField(".RequirePartitionFilter")
	f.SpecField(".TableConstraints")
	f.SpecField(".TableConstraints.ForeignKeys")
	f.SpecField(".TableConstraints.ForeignKeys[].ColumnReferences")
	f.SpecField(".TableConstraints.ForeignKeys[].ColumnReferences[].ReferencedColumn")
	f.SpecField(".TableConstraints.ForeignKeys[].ColumnReferences[].ReferencingColumn")
	f.SpecField(".TableConstraints.ForeignKeys[].Name")
	f.SpecField(".TableConstraints.ForeignKeys[].ReferencedTable")
	f.SpecField(".TableConstraints.ForeignKeys[].ReferencedTable.DatasetId")
	f.SpecField(".TableConstraints.ForeignKeys[].ReferencedTable.ProjectId")
	f.SpecField(".TableConstraints.ForeignKeys[].ReferencedTable.TableId")
	f.SpecField(".TableConstraints.PrimaryKey")
	f.SpecField(".TableConstraints.PrimaryKey.Columns")
	f.SpecField(".TimePartitioning")
	f.SpecField(".TimePartitioning.ExpirationMs")
	f.SpecField(".TimePartitioning.Field")
	f.SpecField(".TimePartitioning.Type")
	f.SpecField(".View")
	f.SpecField(".View.Query")
	f.SpecField(".View.UseLegacySql")

	// ExternalDataConfiguration spec subfields
	f.SpecField(".ExternalDataConfiguration")
	f.SpecField(".ExternalDataConfiguration.Autodetect")
	f.SpecField(".ExternalDataConfiguration.AvroOptions")
	f.SpecField(".ExternalDataConfiguration.AvroOptions.UseAvroLogicalTypes")
	f.SpecField(".ExternalDataConfiguration.Compression")
	f.SpecField(".ExternalDataConfiguration.CsvOptions")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.AllowJaggedRows")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.AllowQuotedNewlines")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.Encoding")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.FieldDelimiter")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.Quote")
	f.SpecField(".ExternalDataConfiguration.CsvOptions.SkipLeadingRows")
	f.SpecField(".ExternalDataConfiguration.FileSetSpecType")
	f.SpecField(".ExternalDataConfiguration.GoogleSheetsOptions")
	f.SpecField(".ExternalDataConfiguration.GoogleSheetsOptions.Range")
	f.SpecField(".ExternalDataConfiguration.GoogleSheetsOptions.SkipLeadingRows")
	f.SpecField(".ExternalDataConfiguration.HivePartitioningOptions")
	f.SpecField(".ExternalDataConfiguration.HivePartitioningOptions.Mode")
	f.SpecField(".ExternalDataConfiguration.HivePartitioningOptions.RequirePartitionFilter")
	f.SpecField(".ExternalDataConfiguration.IgnoreUnknownValues")
	f.SpecField(".ExternalDataConfiguration.JsonOptions")
	f.SpecField(".ExternalDataConfiguration.JsonOptions.Encoding")
	f.SpecField(".ExternalDataConfiguration.MaxBadRecords")
	f.SpecField(".ExternalDataConfiguration.MetadataCacheMode")
	f.SpecField(".ExternalDataConfiguration.ObjectMetadata")
	f.SpecField(".ExternalDataConfiguration.ParquetOptions")
	f.SpecField(".ExternalDataConfiguration.ParquetOptions.EnableListInference")
	f.SpecField(".ExternalDataConfiguration.ParquetOptions.EnumAsString")
	f.SpecField(".ExternalDataConfiguration.SourceFormat")
	f.SpecField(".ExternalDataConfiguration.SourceUris")

	// Status fields
	f.StatusField(".CreationTime")
	f.StatusField(".Etag")
	f.StatusField(".LastModifiedTime")
	f.StatusField(".Location")
	f.StatusField(".NumBytes")
	f.StatusField(".NumLongTermBytes")
	f.StatusField(".NumRows")
	f.StatusField(".SelfLink")
	f.StatusField(".Type")

	// Fields handled by hierarchical identity (ParentRef / ResourceID)
	f.IdentityField(".Id")
	f.IdentityField(".TableReference")
	f.IdentityField(".TableReference.DatasetId")
	f.IdentityField(".TableReference.ProjectId")
	f.IdentityField(".TableReference.TableId")

	// Schema fields: KRM stores schema as a JSON string, which is parsed/marshaled
	// into pb.TableSchema. The raw random proto structs cannot round-trip losslessly
	// through JSON without policy tag expansion and field truncation.
	f.Unimplemented_NotYetTriaged(".Schema")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.Schema")

	// Unimplemented / Not Yet Triaged proto fields
	f.Unimplemented_NotYetTriaged(".Kind")
	f.Unimplemented_NotYetTriaged(".BiglakeConfiguration")
	f.Unimplemented_NotYetTriaged(".CloneDefinition")
	f.Unimplemented_NotYetTriaged(".DefaultCollation")
	f.Unimplemented_NotYetTriaged(".DefaultRoundingMode")
	f.Unimplemented_NotYetTriaged(".ExternalCatalogTableOptions")
	f.Unimplemented_NotYetTriaged(".ManagedTableType")
	f.Unimplemented_NotYetTriaged(".MaterializedViewStatus")
	f.Unimplemented_NotYetTriaged(".MaterializedView.LastRefreshTime")
	f.Unimplemented_NotYetTriaged(".MaterializedView.MaxStaleness")
	f.Unimplemented_NotYetTriaged(".Model")
	f.Unimplemented_NotYetTriaged(".NumActiveLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumActivePhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumCurrentPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumLongTermLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumLongTermPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumPartitions")
	f.Unimplemented_NotYetTriaged(".NumPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTimeTravelPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTotalLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTotalPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".PartitionDefinition")
	f.Unimplemented_NotYetTriaged(".PolicyMember")
	f.Unimplemented_NotYetTriaged(".Replicas")
	f.Unimplemented_NotYetTriaged(".ResourceTags")
	f.Unimplemented_NotYetTriaged(".Restrictions")
	f.Unimplemented_NotYetTriaged(".SnapshotDefinition")
	f.Unimplemented_NotYetTriaged(".StreamingBuffer")
	f.Unimplemented_NotYetTriaged(".TableReplicationInfo")
	f.Unimplemented_NotYetTriaged(".TimePartitioning.RequirePartitionFilter")
	f.Unimplemented_NotYetTriaged(".View.ForeignDefinitions")
	f.Unimplemented_NotYetTriaged(".View.PrivacyPolicy")
	f.Unimplemented_NotYetTriaged(".View.UseExplicitColumnNames")
	f.Unimplemented_NotYetTriaged(".View.UserDefinedFunctionResources")

	// ExternalDataConfiguration unimplemented subfields
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.BigtableOptions")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ConnectionId")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.NullMarker")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.NullMarkers")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.PreserveAsciiControlCharacters")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.SourceColumnMatch")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DateFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DatetimeFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DecimalTargetTypes")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.HivePartitioningOptions.Fields")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.HivePartitioningOptions.SourceUriPrefix")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.JsonExtension")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ParquetOptions.MapTargetType")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ReferenceFileSchemaUri")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimeFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimeZone")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimestampFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimestampTargetPrecision")

	// JSON bookkeeping fields
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".Clustering.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Clustering.NullFields")
	f.Ignore_JSONBookkeeping(".EncryptionConfiguration.ForceSendFields")
	f.Ignore_JSONBookkeeping(".EncryptionConfiguration.NullFields")
	f.Ignore_JSONBookkeeping(".MaterializedView.ForceSendFields")
	f.Ignore_JSONBookkeeping(".MaterializedView.NullFields")
	f.Ignore_JSONBookkeeping(".RangePartitioning.ForceSendFields")
	f.Ignore_JSONBookkeeping(".RangePartitioning.NullFields")
	f.Ignore_JSONBookkeeping(".RangePartitioning.Range.ForceSendFields")
	f.Ignore_JSONBookkeeping(".RangePartitioning.Range.NullFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.NullFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].NullFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].ColumnReferences[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].ColumnReferences[].NullFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].ReferencedTable.ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.ForeignKeys[].ReferencedTable.NullFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.PrimaryKey.ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableConstraints.PrimaryKey.NullFields")
	f.Ignore_JSONBookkeeping(".TableReference.ForceSendFields")
	f.Ignore_JSONBookkeeping(".TableReference.NullFields")
	f.Ignore_JSONBookkeeping(".TimePartitioning.ForceSendFields")
	f.Ignore_JSONBookkeeping(".TimePartitioning.NullFields")
	f.Ignore_JSONBookkeeping(".View.ForceSendFields")
	f.Ignore_JSONBookkeeping(".View.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.AvroOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.AvroOptions.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.CsvOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.CsvOptions.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.GoogleSheetsOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.GoogleSheetsOptions.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.HivePartitioningOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.HivePartitioningOptions.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.JsonOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.JsonOptions.NullFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.ParquetOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ExternalDataConfiguration.ParquetOptions.NullFields")

	f.FilterSpec = func(in *api.Table) {
		if in.Labels == nil {
			in.Labels = map[string]string{}
		}
		in.Labels["managed-by-cnrm"] = "true"

		if in.Clustering != nil && len(in.Clustering.Fields) == 0 {
			in.Clustering = nil
		}

		if in.RangePartitioning != nil && in.RangePartitioning.Range == nil {
			in.RangePartitioning.Range = &api.RangePartitioningRange{}
		}

		if in.View != nil {
			// ToProto defaults UseLegacySql to true if unset and sets ForceSendFields
			in.View.UseLegacySql = true
			in.View.ForceSendFields = []string{"UseLegacySql"}
		}

		if in.MaterializedView != nil {
			// ToProto defaults EnableRefresh to true if unset
			in.MaterializedView.EnableRefresh = true
			if in.MaterializedView.RefreshIntervalMs == 0 {
				in.MaterializedView.RefreshIntervalMs = 1800000
			}
		}

		if in.TableConstraints != nil {
			for _, fk := range in.TableConstraints.ForeignKeys {
				if fk != nil {
					// KRM ForeignKey supports a single ColumnReferences element
					if len(fk.ColumnReferences) > 1 {
						fk.ColumnReferences = fk.ColumnReferences[:1]
					} else if len(fk.ColumnReferences) == 0 {
						fk.ColumnReferences = []*api.TableConstraintsForeignKeysColumnReferences{{}}
					}
					if fk.ReferencedTable == nil {
						fk.ReferencedTable = &api.TableConstraintsForeignKeysReferencedTable{}
					}
				}
			}
		}

		if in.ExternalDataConfiguration != nil {
			if in.ExternalDataConfiguration.Compression == "" {
				in.ExternalDataConfiguration.Compression = "NONE"
			}
			if in.ExternalDataConfiguration.CsvOptions != nil {
				if in.ExternalDataConfiguration.CsvOptions.FieldDelimiter == "" {
					in.ExternalDataConfiguration.CsvOptions.FieldDelimiter = ","
				}
				if in.ExternalDataConfiguration.CsvOptions.Encoding == "" {
					in.ExternalDataConfiguration.CsvOptions.Encoding = "UTF8"
				}
			}
			if in.ExternalDataConfiguration.JsonOptions != nil {
				if in.ExternalDataConfiguration.JsonOptions.Encoding == "" {
					in.ExternalDataConfiguration.JsonOptions.Encoding = "UTF8"
				}
			}
		}
	}

	return f
}

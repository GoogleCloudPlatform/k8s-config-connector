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

package bigquery

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	pb "google.golang.org/api/bigquery/v2"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(bigQueryTableFuzzer())
}

func bigQueryTableFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&pb.Table{},
		BigQueryTableSpec_FromProto, BigQueryTableSpec_ToProto,
		BigQueryTableStatus_FromProto, BigQueryTableStatus_ToProto,
	)

	f.SpecField(".Clustering")
	f.SpecField(".Description")
	f.SpecField(".EncryptionConfiguration")
	f.SpecField(".ExpirationTime")
	f.SpecField(".ExternalDataConfiguration")
	f.SpecField(".FriendlyName")
	f.SpecField(".Labels")
	f.SpecField(".MaterializedView")
	f.SpecField(".MaxStaleness")
	f.SpecField(".RangePartitioning")
	f.SpecField(".RequirePartitionFilter")
	f.SpecField(".Schema")
	f.SpecField(".TableConstraints")
	f.SpecField(".TimePartitioning")
	f.SpecField(".View")

	f.StatusField(".CreationTime")
	f.StatusField(".Etag")
	f.StatusField(".LastModifiedTime")
	f.StatusField(".Location")
	f.StatusField(".NumBytes")
	f.StatusField(".NumRows")
	f.StatusField(".SelfLink")
	f.StatusField(".Type")

	f.IdentityField(".Id")
	f.IdentityField(".TableReference")

	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".Kind")
	f.Ignore_JSONBookkeeping(".ServerResponse")

	f.Unimplemented_NotYetTriaged(".BiglakeConfiguration")
	f.Unimplemented_NotYetTriaged(".CloneDefinition")
	f.Unimplemented_NotYetTriaged(".DefaultCollation")
	f.Unimplemented_NotYetTriaged(".DefaultRoundingMode")
	f.Unimplemented_NotYetTriaged(".ExternalCatalogTableOptions")
	f.Unimplemented_NotYetTriaged(".ManagedTableType")
	f.Unimplemented_NotYetTriaged(".MaterializedViewStatus")
	f.Unimplemented_NotYetTriaged(".Model")
	f.Unimplemented_NotYetTriaged(".NumActiveLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumActivePhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumCurrentPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumLongTermBytes")
	f.Unimplemented_NotYetTriaged(".NumLongTermLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumLongTermPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumPartitions")
	f.Unimplemented_NotYetTriaged(".NumPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTimeTravelPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTotalLogicalBytes")
	f.Unimplemented_NotYetTriaged(".NumTotalPhysicalBytes")
	f.Unimplemented_NotYetTriaged(".PartitionDefinition")
	f.Unimplemented_NotYetTriaged(".Replicas")
	f.Unimplemented_NotYetTriaged(".ResourceTags")
	f.Unimplemented_NotYetTriaged(".Restrictions")
	f.Unimplemented_NotYetTriaged(".SnapshotDefinition")
	f.Unimplemented_NotYetTriaged(".StreamingBuffer")
	f.Unimplemented_NotYetTriaged(".TableReplicationInfo")

	f.Unimplemented_NotYetTriaged(".Schema.ForeignTypeInfo")
	f.Unimplemented_NotYetTriaged(".Schema.Fields[].Fields")

	f.Unimplemented_NotYetTriaged(".TimePartitioning.RequirePartitionFilter")

	f.Unimplemented_NotYetTriaged(".MaterializedView.LastRefreshTime")
	f.Unimplemented_NotYetTriaged(".MaterializedView.MaxStaleness")

	f.Unimplemented_NotYetTriaged(".View.ForeignDefinitions")
	f.Unimplemented_NotYetTriaged(".View.PrivacyPolicy")
	f.Unimplemented_NotYetTriaged(".View.UseExplicitColumnNames")
	f.Unimplemented_NotYetTriaged(".View.UserDefinedFunctionResources")

	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ConnectionId")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DateFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DatetimeFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.DecimalTargetTypes")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.JsonExtension")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ReferenceFileSchemaUri")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimeFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimeZone")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimestampFormat")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.TimestampTargetPrecision")

	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.Schema.ForeignTypeInfo")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.Schema.Fields[].Fields")

	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.NullMarker")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.NullMarkers")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.PreserveAsciiControlCharacters")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.CsvOptions.SourceColumnMatch")

	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.HivePartitioningOptions.Fields")
	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.HivePartitioningOptions.SourceUriPrefix")

	f.Unimplemented_NotYetTriaged(".ExternalDataConfiguration.ParquetOptions.MapTargetType")

	f.FilterSpec = func(in *pb.Table) {
		if in.Labels == nil {
			in.Labels = map[string]string{}
		}
		in.Labels["managed-by-cnrm"] = "true"

		if in.MaterializedView != nil {
			in.MaterializedView.EnableRefresh = true
			if in.MaterializedView.RefreshIntervalMs == 0 {
				in.MaterializedView.RefreshIntervalMs = 1800000
			}
		}

		if in.View != nil {
			in.View.UseLegacySql = true
		}

		if in.TableConstraints != nil {
			for _, fk := range in.TableConstraints.ForeignKeys {
				if len(fk.ColumnReferences) > 1 {
					fk.ColumnReferences = fk.ColumnReferences[:1]
				}
			}
		}
	}

	return f
}

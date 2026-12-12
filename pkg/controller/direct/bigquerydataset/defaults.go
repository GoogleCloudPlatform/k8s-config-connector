// Copyright 2025 Google LLC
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

package bigquerydataset

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
)

const defaultMaxTimeTravelHours = int64(168) // 7 days (in hours)

func ApplyBigQueryDatasetGCPDefaults(mapCtx *direct.MapContext, in *krm.BigQueryDatasetSpec, out *bigqueryv2.Dataset, actual *bigqueryv2.Dataset) {
	if in == nil {
		return
	}
	if in.MaxTimeTravelHours == nil {
		out.MaxTimeTravelHours = defaultMaxTimeTravelHours
	}
	if in.Access == nil && actual != nil {
		out.Access = actual.Access
	}
	if len(in.Replicas) == 0 && actual != nil && len(actual.Replicas) > 0 {
		// Preserve existing replicas when spec.replicas is omitted (e.g. adoption).
		// To drop all secondary replicas, specify only the primary replica in spec.replicas.
		out.Replicas = cloneReplicas(actual.Replicas)
	}
	normalizeReplicaIDs(out.Replicas)
}

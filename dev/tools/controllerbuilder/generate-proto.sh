#!/bin/bash
# Copyright 2024 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.



set -o errexit
set -o nounset
set -o pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CALLER_DIR="$(pwd)"

cd ${REPO_ROOT}/dev/tools/controllerbuilder

# We share the version with mockgcp, which is maybe a boundary violation, but is convenient.
# (It would be confusing if these were out of sync!)
# Extract the default git commit SHA version of the googleapis repository from apis/git.versions
DEFAULT_GOOGLE_API_VERSION=$(grep https://github.com/googleapis/googleapis ${REPO_ROOT}/apis/git.versions | awk '{print $2}')

# Check for --force flag or env var FORCE_GENERATE_PROTOS=1
FORCE_GENERATE="${FORCE_GENERATE_PROTOS:-0}"
if [[ "${1:-}" == "--force" || "${1:-}" == "-f" ]]; then
    FORCE_GENERATE=1
    shift
fi

# Take googleapi version as parameter, default to version from git.versions.
# Use "HEAD" to get the latest from remote.
GOOGLEAPI_VERSION=${1:-$DEFAULT_GOOGLE_API_VERSION}

# Take output path as parameter, default to .build/googleapis.pb
OUTPUT_PATH=${2:-"${REPO_ROOT}/.build/googleapis.pb"}
if [[ "${OUTPUT_PATH}" != /* ]]; then
    OUTPUT_PATH="$(realpath -m "${CALLER_DIR}/${OUTPUT_PATH}")"
fi

THIRD_PARTY="${REPO_ROOT}/.build/third_party"
mkdir -p "${THIRD_PARTY}/"

DEFAULT_GOOGLEAPI_DIR="${THIRD_PARTY}/googleapis"
if [ ! -d "${DEFAULT_GOOGLEAPI_DIR}" ]; then
    git clone --depth 1 https://github.com/googleapis/googleapis.git "${DEFAULT_GOOGLEAPI_DIR}"
fi

if [ "${GOOGLEAPI_VERSION}" == "HEAD" ]; then
    echo "Fetching latest googleapis for HEAD version"
    cd "${DEFAULT_GOOGLEAPI_DIR}"
    GOOGLEAPI_VERSION=$(git ls-remote https://github.com/googleapis/googleapis.git refs/heads/master | awk '{print $1}')
fi

if [ -n "${2:-}" ]; then
    # Explicitly provided output path, use it directly
    VERSIONED_OUTPUT_PATH="${OUTPUT_PATH}"
else
    # Default output path, version it with the SHA.
    # ${OUTPUT_PATH%.pb} strips the suffix '.pb' from the path, then we append the SHA.
    VERSIONED_OUTPUT_PATH="${OUTPUT_PATH%.pb}-${GOOGLEAPI_VERSION}.pb"
fi

sync_output_path() {
    if [ "${VERSIONED_OUTPUT_PATH}" != "${OUTPUT_PATH}" ]; then
        if [[ "${OUTPUT_PATH}" -ef "${VERSIONED_OUTPUT_PATH}" ]]; then
            return 0
        fi
        local tmp="${OUTPUT_PATH}.tmp.$$"
        ln -f "${VERSIONED_OUTPUT_PATH}" "${tmp}" 2>/dev/null || cp "${VERSIONED_OUTPUT_PATH}" "${tmp}"
        mv -f "${tmp}" "${OUTPUT_PATH}"
    fi
}

# Fast-path check: if versioned pb file already exists, matches script hash, and force is not set, exit immediately
SCRIPT_HASH=$(sha256sum "${REPO_ROOT}/dev/tools/controllerbuilder/generate-proto.sh" | awk '{print $1}')
if [[ "${FORCE_GENERATE}" != "1" ]] && [ -f "${VERSIONED_OUTPUT_PATH}" ] && [ -f "${VERSIONED_OUTPUT_PATH}.hash" ]; then
    if [ "$(cat "${VERSIONED_OUTPUT_PATH}.hash" 2>/dev/null)" == "${SCRIPT_HASH}" ]; then
        sync_output_path
        exit 0
    fi
fi

if [[ "${FORCE_GENERATE}" != "1" ]] && [[ "${SKIP_GENERATE_PROTOS:-0}" == "1" ]] && [ -f "${VERSIONED_OUTPUT_PATH}" ]; then
    echo "Skipping generate-proto.sh as requested by SKIP_GENERATE_PROTOS=1 and output file exists: ${VERSIONED_OUTPUT_PATH}"
    sync_output_path
    exit 0
fi

if [ "${GOOGLEAPI_VERSION}" == "${DEFAULT_GOOGLE_API_VERSION}" ]; then
    VERSION_DIR="${DEFAULT_GOOGLEAPI_DIR}"
else
    VERSION_DIR="${THIRD_PARTY}/googleapis-${GOOGLEAPI_VERSION}"
    if [ ! -d "${VERSION_DIR}" ]; then
        git clone --depth 1 https://github.com/googleapis/googleapis.git "${VERSION_DIR}"
    fi
fi

cd "${VERSION_DIR}"

if ! git cat-file -e ${GOOGLEAPI_VERSION}^{commit} 2> /dev/null; then
    echo "Fetching googleapis git objects to find version ${GOOGLEAPI_VERSION}"
    git fetch origin ${GOOGLEAPI_VERSION}
fi

git reset --hard ${GOOGLEAPI_VERSION}

# Overwrite config.proto with the updated version that has DeploymentGroup
mkdir -p google/cloud/config/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/config/v1/config.proto google/cloud/config/v1/config.proto

# Overwrite biglake protos with the updated version that has IcebergCatalog
mkdir -p google/cloud/biglake/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/biglake/v1/* google/cloud/biglake/v1/

# Overwrite biglake hive protos with the updated version that has HiveCatalog
mkdir -p google/cloud/biglake/hive/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/biglake/hive/v1/* google/cloud/biglake/hive/v1/

# Overwrite auditmanager protos with the updated version that has AuditSchedule
mkdir -p google/cloud/auditmanager/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/auditmanager/v1/* google/cloud/auditmanager/v1/

# Overwrite datacatalog lineage configmanagement protos with the updated version that has Config
mkdir -p google/cloud/datacatalog/lineage/configmanagement/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/datacatalog/lineage/configmanagement/v1/* google/cloud/datacatalog/lineage/configmanagement/v1/

# Overwrite lustre protos with the updated version that has Mirror
mkdir -p google/cloud/lustre/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/lustre/v1/* google/cloud/lustre/v1/

# Overwrite catalog.proto with the updated version that has MetadataFeed
mkdir -p google/cloud/dataplex/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/dataplex/v1/catalog.proto google/cloud/dataplex/v1/catalog.proto

# Overwrite backupdr protos with the updated version that has AutoProtectionPolicy, RestoreVerificationPlan and RestoreTemplate
mkdir -p google/cloud/backupdr/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/backupdr/v1/* google/cloud/backupdr/v1/

# Overwrite developerconnect protos with the updated version that has GitProxyConfig.http_proxy_base_uri
mkdir -p google/cloud/developerconnect/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/developerconnect/v1/* google/cloud/developerconnect/v1/

# Overwrite logging_config.proto with the updated version that has LogScope
mkdir -p google/logging/v2
cp ${REPO_ROOT}/mockgcp/apis/google/logging/v2/logging_config.proto google/logging/v2/logging_config.proto

# Overwrite dlp.proto with the updated version that has ContentPolicy
mkdir -p google/privacy/dlp/v2
cp ${REPO_ROOT}/mockgcp/apis/google/privacy/dlp/v2/dlp.proto google/privacy/dlp/v2/dlp.proto

# Overwrite dialogflow cx v3 protos with the updated version that has Tool
mkdir -p google/cloud/dialogflow/cx/v3
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/dialogflow/cx/v3/* google/cloud/dialogflow/cx/v3/

# Overwrite dataform v1 protos with the updated version that has Workspace.disable_moves
mkdir -p google/cloud/dataform/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/dataform/v1/* google/cloud/dataform/v1/

# Overwrite memorystore.proto with the updated version that has zones and active_zones
mkdir -p google/cloud/memorystore/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/memorystore/v1/memorystore.proto google/cloud/memorystore/v1/memorystore.proto

# Overwrite cloud_redis_cluster.proto with the updated version that has zones and active_zones
mkdir -p google/cloud/redis/cluster/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/redis/cluster/v1/cloud_redis_cluster.proto google/cloud/redis/cluster/v1/cloud_redis_cluster.proto

# Overwrite tasks v2 protos with the updated version that has CmekConfig
mkdir -p google/cloud/tasks/v2
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/tasks/v2/* google/cloud/tasks/v2/

# Overwrite apphub protos with the updated version that has Boundary
mkdir -p google/cloud/apphub/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/apphub/v1/* google/cloud/apphub/v1/

# Overwrite secretmanager v1 protos with the updated version that has Backup
mkdir -p google/cloud/secretmanager/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/secretmanager/v1/* google/cloud/secretmanager/v1/

# Overwrite firestore admin v1 protos with the updated version that has expiration_offset, DataAccessMode, and RealtimeUpdatesMode
mkdir -p google/firestore/admin/v1
cp ${REPO_ROOT}/mockgcp/apis/google/firestore/admin/v1/* google/firestore/admin/v1/

# Overwrite bigtable instance.proto with the updated version that has Instance.edition
mkdir -p google/bigtable/admin/v2
cp ${REPO_ROOT}/mockgcp/apis/google/bigtable/admin/v2/* google/bigtable/admin/v2/

# Overwrite sql v1beta4 protos with the updated version that has database_roles
mkdir -p google/cloud/sql/v1beta4
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/sql/v1beta4/* google/cloud/sql/v1beta4/

# Overwrite alloydb v1beta protos with the updated version that has DataplexConfig
mkdir -p google/cloud/alloydb/v1beta
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/alloydb/v1beta/* google/cloud/alloydb/v1beta/

# Overwrite networkconnectivity hub.proto with updated version that has ExportPscConfig
mkdir -p google/cloud/networkconnectivity/v1
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/networkconnectivity/v1/* google/cloud/networkconnectivity/v1/

# Patch cloud_sql_resources.proto to include connection_pool_config if missing
if [ -f google/cloud/sql/v1beta4/cloud_sql_resources.proto ] && ! grep -q "connection_pool_config" google/cloud/sql/v1beta4/cloud_sql_resources.proto; then
  sed -i '/enable_dataplex_integration = 41;/a \ \ optional ConnectionPoolConfig connection_pool_config = 45;' google/cloud/sql/v1beta4/cloud_sql_resources.proto
  cat >> google/cloud/sql/v1beta4/cloud_sql_resources.proto <<EOF

message ConnectionPoolFlags {
  string name = 1;
  string value = 2;
}

message ConnectionPoolConfig {
  optional bool connection_pooling_enabled = 1;
  repeated ConnectionPoolFlags flags = 8;
  optional int32 pooler_count = 9;
}
EOF
fi

# Patch monitoring dashboard metrics.proto to include OpsAnalyticsQuery
sed -i '/string prometheus_query = 6;/a \ \ \ \ // A query used to fetch time series with SQL.\n    OpsAnalyticsQuery ops_analytics_query = 8;' google/monitoring/dashboard/v1/metrics.proto
cat >> google/monitoring/dashboard/v1/metrics.proto <<EOF

// A query that produces an aggregated response and supporting data.
message OpsAnalyticsQuery {
  // A SQL query to fetch time series, category series, or numeric series data.
  string sql = 2;
}
EOF

# Patch cloud_sql_resources.proto to include FinalBackupConfig, retain_backups_on_delete, and enhanced_query_insights_enabled if missing
if ! grep -q "final_backup_config" google/cloud/sql/v1beta4/cloud_sql_resources.proto; then
cat >> google/cloud/sql/v1beta4/cloud_sql_resources.proto <<EOF

// Config used to determine the final backup settings for the instance.
message FinalBackupConfig {
  // Whether the final backup is enabled for the instance.
  google.protobuf.BoolValue enabled = 1;

  // The number of days to retain the final backup after the instance deletion.
  google.protobuf.Int32Value retention_days = 2;
}
EOF
sed -i '/message InsightsConfig {/a \ \ google.protobuf.BoolValue enhanced_query_insights_enabled = 10;' google/cloud/sql/v1beta4/cloud_sql_resources.proto
sed -i '/message Settings {/a \ \ FinalBackupConfig final_backup_config = 101;\n  google.protobuf.BoolValue retain_backups_on_delete = 102;' google/cloud/sql/v1beta4/cloud_sql_resources.proto
fi

# Patch spanner_instance_admin.proto to include advanced autoscaling fields if missing
if ! grep -q "autoscaling_target_total_cpu_utilization_percent" google/spanner/admin/instance/v1/spanner_instance_admin.proto; then
  sed -i '/int32 storage_utilization_percent = 2/,/;/ s/;/;\n    int32 total_cpu_utilization_percent = 4;/' google/spanner/admin/instance/v1/spanner_instance_admin.proto
  sed -i '/autoscaling_target_high_priority_cpu_utilization_percent = 2/,/;/ s/;/;\n      int32 autoscaling_target_total_cpu_utilization_percent = 4;\n      bool disable_high_priority_cpu_autoscaling = 5;\n      bool disable_total_cpu_autoscaling = 6;/' google/spanner/admin/instance/v1/spanner_instance_admin.proto
fi
if ! grep -q "replica_type" google/spanner/admin/instance/v1/common.proto; then
  sed -i '/string location = 1/a \ \ int32 replica_type = 2;' google/spanner/admin/instance/v1/common.proto
fi
if ! grep -q "resource_location" google/spanner/admin/instance/v1/spanner_instance_admin.proto; then
  sed -i '/default_backup_schedule_type = 23/,/;/ s/;/;\n  string resource_location = 21;/' google/spanner/admin/instance/v1/spanner_instance_admin.proto
fi

# Patch compute v1 compute.proto to include SecurityPolicyAssociation (which exists in apiv1/computepb) if missing
if ! grep -q "message SecurityPolicyAssociation" google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// The SecurityPolicyAssociation message
message SecurityPolicyAssociation {
  // The resource that the security policy is attached to.
  optional string attachment_id = 103768503;

  // Output only. [Output Only] The display name of the security policy of the association.
  optional string display_name = 4473832;

  // A list of folders to exclude from the security policy.
  repeated string excluded_folders = 310611024;

  // A list of projects to exclude from the security policy.
  repeated string excluded_projects = 283070287;

  // The name for an association.
  optional string name = 3373707;

  // Output only. [Output Only] The security policy ID of the association.
  optional string security_policy_id = 203671817;

  // Output only. [Output Only] The short name of the security policy of the association.
  optional string short_name = 492051566;
}
EOF
fi

# Patch compute v1 compute.proto to include VmExtensionPolicy (which exists in apiv1/computepb) if missing
if ! grep -q "message VmExtensionPolicy " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// Configuration for a specific VM extension.
message VmExtensionPolicyExtensionPolicy {
  // Optional. The specific version of the extension to install. If not set, the latest
  // version is used.
  optional string pinned_version = 446267249;

  // Optional. String-based configuration data for the extension.
  optional string string_config = 318905136;
}

// A LabelSelector is applied to a VM only if it matches all the specified
// labels.
message VmExtensionPolicyLabelSelector {
  // Optional. A map of key-value pairs representing VM labels.
  map<string, string> inclusion_labels = 501312642;
}

// Defines how to select VMs to apply a zone VM extension policy.
message VmExtensionPolicyInstanceSelector {
  // Optional. LabelSelector selects VMs based on their labels.
  optional VmExtensionPolicyLabelSelector label_selector = 349780170;
}

// Represents a VM Extension Policy resource.
message VmExtensionPolicy {
  // Optional. Output only. [Output Only] Current state of the policy: ACTIVE or DELETING.
  enum State {
    // A value indicating that the enum field is not set.
    UNDEFINED_STATE = 0;

    // The policy is active and applied to matching VMs.
    ACTIVE = 314733318;

    // The policy is in the process of being deleted.
    DELETING = 528602024;

    // Default value. Do not use.
    STATE_UNSPECIFIED = 470755401;
  }

  // Output only. [Output Only] Creation timestamp inRFC3339 text format.
  optional string creation_timestamp = 30525366;

  // An optional description of this resource.
  optional string description = 422937596;

  // Required. A map of extension names (for example, "ops-agent") to their corresponding
  // policy configurations.
  map<string, VmExtensionPolicyExtensionPolicy> extension_policies = 227761488;

  // Optional. Output only. [Output Only] Link to the global policy that manages this zone policy, if
  // applicable.
  optional string global_resource_link = 516569583;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is
  // defined by the server.
  optional uint64 id = 3355;

  // Optional. Selectors to target VMs for this policy.
  repeated VmExtensionPolicyInstanceSelector instance_selectors = 520298826;

  // Output only. [Output Only] Type of the resource. Alwayscompute#vmExtensionPolicy.
  optional string kind = 3292052;

  // Optional. Output only. [Output Only] Indicates if this policy is managed by a global policy.
  optional bool managed_by_global = 88605675;

  // Name of the resource. Provided by the client when the resource is created.
  optional string name = 3373707;

  // Optional. Priority of this policy.
  optional int32 priority = 445151652;

  // Output only. [Output Only] Server-defined fully-qualified URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Server-defined URL for this resource's resource id.
  optional string self_link_with_id = 44520962;

  // Optional. Output only. [Output Only] Current state of the policy: ACTIVE or DELETING.
  optional string state = 109757585;

  // Output only. [Output Only] Update timestamp inRFC3339 text format.
  optional string update_timestamp = 120894752;
}

message VmExtensionPolicyList {
  optional string etag = 3123477;
  optional string id = 3355;
  repeated VmExtensionPolicy items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  repeated string unreachables = 243372063;
  optional Warning warning = 50704284;
}

message DeleteZoneVmExtensionPolicyRequest {
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  string vm_extension_policy = 331532730 [(google.api.field_behavior) = REQUIRED];
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

message GetZoneVmExtensionPolicyRequest {
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string vm_extension_policy = 331532730 [(google.api.field_behavior) = REQUIRED];
  string zone = 3744684 [(google.api.field_behavior) = REQUIRED];
}

message InsertZoneVmExtensionPolicyRequest {
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  VmExtensionPolicy vm_extension_policy_resource = 515669235 [(google.api.field_behavior) = REQUIRED];
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

message ListZoneVmExtensionPoliciesRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
  string zone = 3744684 [(google.api.field_behavior) = REQUIRED];
}

message UpdateZoneVmExtensionPolicyRequest {
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  string vm_extension_policy = 331532730 [(google.api.field_behavior) = REQUIRED];
  VmExtensionPolicy vm_extension_policy_resource = 515669235 [(google.api.field_behavior) = REQUIRED];
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

service ZoneVmExtensionPolicies {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteZoneVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies/{vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,zone,vm_extension_policy";
    option (google.cloud.operation_service) = "ZoneOperations";
  }

  rpc Get(GetZoneVmExtensionPolicyRequest) returns (VmExtensionPolicy) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies/{vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,zone,vm_extension_policy";
  }

  rpc Insert(InsertZoneVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "vm_extension_policy_resource"
      post: "/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies"
    };
    option (google.api.method_signature) = "project,zone,vm_extension_policy_resource";
    option (google.cloud.operation_service) = "ZoneOperations";
  }

  rpc List(ListZoneVmExtensionPoliciesRequest) returns (VmExtensionPolicyList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies"
    };
    option (google.api.method_signature) = "project,zone";
  }

  rpc Update(UpdateZoneVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "vm_extension_policy_resource"
      patch: "/compute/v1/projects/{project}/zones/{zone}/vmExtensionPolicies/{vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,zone,vm_extension_policy,vm_extension_policy_resource";
    option (google.cloud.operation_service) = "ZoneOperations";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include CrossSiteNetwork (which exists in apiv1/computepb) if missing
if ! grep -q "message CrossSiteNetwork " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// A resource that represents a cross-site network.
message CrossSiteNetwork {
  // Output only. [Output Only] Creation timestamp in RFC3339 text format.
  optional string creation_timestamp = 30525366;

  // An optional description of the cross-site network.
  optional string description = 422937596;

  // Output only. [Output Only] The unique identifier for the resource type. The server generates this identifier.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Always compute#crossSiteNetwork for cross-site networks.
  optional string kind = 3292052;

  // Name of the resource. Provided by the client when the resource is created.
  optional string name = 3373707;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;
}

// A request message for CrossSiteNetworks.Delete.
message DeleteCrossSiteNetworkRequest {
  // Name of the cross-site network to delete.
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  optional string request_id = 37109963;
}

// A request message for CrossSiteNetworks.Get.
message GetCrossSiteNetworkRequest {
  // Name of the cross-site network to return.
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
}

// A request message for CrossSiteNetworks.Insert.
message InsertCrossSiteNetworkRequest {
  CrossSiteNetwork cross_site_network_resource = 30896696 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  optional string request_id = 37109963;
}

// Response to the list request that contains a list of cross-site networks.
message CrossSiteNetworkList {
  optional string etag = 3123477;
  optional string id = 3355;
  repeated CrossSiteNetwork items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  repeated string unreachables = 243372063;
  optional Warning warning = 50704284;
}

// A request message for CrossSiteNetworks.List.
message ListCrossSiteNetworksRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

// A request message for CrossSiteNetworks.Patch.
message PatchCrossSiteNetworkRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];
  CrossSiteNetwork cross_site_network_resource = 30896696 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  optional string update_mask = 500078867;
}

// The CrossSiteNetworks API.
service CrossSiteNetworks {
  option (google.api.default_host) = "compute.googleapis.com";

  rpc Delete(DeleteCrossSiteNetworkRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}"
    };
    option (google.api.method_signature) = "project,cross_site_network";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  rpc Get(GetCrossSiteNetworkRequest) returns (CrossSiteNetwork) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}"
    };
    option (google.api.method_signature) = "project,cross_site_network";
  }

  rpc Insert(InsertCrossSiteNetworkRequest) returns (Operation) {
    option (google.api.http) = {
      body: "cross_site_network_resource"
      post: "/compute/v1/projects/{project}/global/crossSiteNetworks"
    };
    option (google.api.method_signature) = "project,cross_site_network_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  rpc List(ListCrossSiteNetworksRequest) returns (CrossSiteNetworkList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/crossSiteNetworks"
    };
    option (google.api.method_signature) = "project";
  }

  rpc Patch(PatchCrossSiteNetworkRequest) returns (Operation) {
    option (google.api.http) = {
      body: "cross_site_network_resource"
      patch: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}"
    };
    option (google.api.method_signature) = "project,cross_site_network,cross_site_network_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include GlobalVmExtensionPolicy (which exists in discovery) if missing
if ! grep -q "message GlobalVmExtensionPolicy " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// Configuration for a specific VM extension.
message GlobalVmExtensionPolicyExtensionPolicy {
  // Optional. The specific version of the extension to install. If not set, the latest
  // version is used.
  optional string pinned_version = 446267249;

  // Optional. String-based configuration data for the extension.
  optional string string_config = 318905136;
}

// A LabelSelector is applied to a VM only if it matches all the specified
// labels.
message GlobalVmExtensionPolicyLabelSelector {
  // Optional. A map of key-value pairs representing VM labels.
  map<string, string> inclusion_labels = 501312642;
}

// Defines how to select VMs to apply a global VM extension policy.
message GlobalVmExtensionPolicyInstanceSelector {
  // Optional. LabelSelector selects VMs based on their labels.
  optional GlobalVmExtensionPolicyLabelSelector label_selector = 349780170;
}

// Status of the rollout for a single location.
message GlobalVmExtensionPolicyRolloutOperationRolloutStatusRolloutMetadataLocationRolloutStatus {
  // Output only. [Output Only] The state of the location rollout.
  optional string state = 109757585;
}

// Metadata for a rollout operation.
message GlobalVmExtensionPolicyRolloutOperationRolloutStatusRolloutMetadata {
  // Output only. [Output Only] The rollout status for each location.
  map<string, GlobalVmExtensionPolicyRolloutOperationRolloutStatusRolloutMetadataLocationRolloutStatus> location_rollout_status = 278036490;

  // Output only. [Output Only] The name of the rollout.
  optional string rollout = 303366577;

  // Output only. [Output Only] The name of the rollout plan.
  optional string rollout_plan = 459057399;

  // Output only. [Output Only] The overall state of the rollout.
  optional string state = 109757585;
}

// Status of the rollout operation.
message GlobalVmExtensionPolicyRolloutOperationRolloutStatus {
  // Output only. [Output Only] The current rollouts for the latest version of the resource.
  repeated GlobalVmExtensionPolicyRolloutOperationRolloutStatusRolloutMetadata current_rollouts = 39829736;

  // Output only. [Output Only] The last completed rollout resource.
  optional GlobalVmExtensionPolicyRolloutOperationRolloutStatusRolloutMetadata previous_rollout = 375749737;
}

// Input for a rollout operation.
message GlobalVmExtensionPolicyRolloutOperationRolloutInput {
  // Optional. Specifies the behavior of the rollout if a conflict is detected.
  optional string conflict_behavior = 115729439;

  // Optional. The name of the rollout plan.
  optional string name = 3373707;

  // Optional. Specifies the predefined rollout plan for the policy.
  optional string predefined_rollout_plan = 364023440;

  // Optional. The UUID that identifies a policy rollout retry attempt.
  optional string retry_uuid = 472838898;
}

// Represents the rollout operation.
message GlobalVmExtensionPolicyRolloutOperation {
  // Required. The rollout input which defines the rollout plan.
  optional GlobalVmExtensionPolicyRolloutOperationRolloutInput rollout_input = 265745340;

  // Output only. [Output Only] The rollout status of the policy.
  optional GlobalVmExtensionPolicyRolloutOperationRolloutStatus rollout_status = 476426816;
}

// Represents a Global VM Extension Policy resource.
message GlobalVmExtensionPolicy {
  // Output only. [Output Only] Creation timestamp inRFC3339 text format.
  optional string creation_timestamp = 30525366;

  // An optional description of this resource.
  optional string description = 422937596;

  // Required. A map of extension names (for example, "ops-agent") to their corresponding
  // policy configurations.
  map<string, GlobalVmExtensionPolicyExtensionPolicy> extension_policies = 227761488;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is
  // defined by the server.
  optional uint64 id = 3355;

  // Optional. Selectors to target VMs for this policy.
  repeated GlobalVmExtensionPolicyInstanceSelector instance_selectors = 520298826;

  // Output only. [Output Only] Type of the resource. Alwayscompute#globalVmExtensionPolicy.
  optional string kind = 3292052;

  // Name of the resource. Provided by the client when the resource is created.
  optional string name = 3373707;

  // Optional. Priority of this policy.
  optional int32 priority = 445151652;

  // Required. The rollout strategy and status.
  optional GlobalVmExtensionPolicyRolloutOperation rollout_operation = 486746201;

  // Output only. [Output Only] The scoped resource status. It's only for tracking the
  // purging status of the policy.
  optional string scoped_resource_status = 181976980;

  // Output only. [Output Only] Server-defined fully-qualified URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Server-defined URL for this resource's resource id.
  optional string self_link_with_id = 44520962;

  // Output only. [Output Only] Update timestamp inRFC3339 text format.
  optional string update_timestamp = 120894752;
}

message GlobalVmExtensionPolicyList {
  optional string etag = 3123477;
  optional string id = 3355;
  repeated GlobalVmExtensionPolicy items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  repeated string unreachables = 243372063;
  optional Warning warning = 50704284;
}

message DeleteGlobalVmExtensionPolicyRequest {
  string global_vm_extension_policy = 8334110 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
}

message GetGlobalVmExtensionPolicyRequest {
  string global_vm_extension_policy = 8334110 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
}

message InsertGlobalVmExtensionPolicyRequest {
  GlobalVmExtensionPolicy global_vm_extension_policy_resource = 101542927 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
}

message ListGlobalVmExtensionPoliciesRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

message UpdateGlobalVmExtensionPolicyRequest {
  string global_vm_extension_policy = 8334110 [(google.api.field_behavior) = REQUIRED];
  GlobalVmExtensionPolicy global_vm_extension_policy_resource = 101542927 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
}

service GlobalVmExtensionPolicies {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteGlobalVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/global/vmExtensionPolicies/{global_vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,global_vm_extension_policy";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  rpc Get(GetGlobalVmExtensionPolicyRequest) returns (GlobalVmExtensionPolicy) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/vmExtensionPolicies/{global_vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,global_vm_extension_policy";
  }

  rpc Insert(InsertGlobalVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "global_vm_extension_policy_resource"
      post: "/compute/v1/projects/{project}/global/vmExtensionPolicies"
    };
    option (google.api.method_signature) = "project,global_vm_extension_policy_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  rpc List(ListGlobalVmExtensionPoliciesRequest) returns (GlobalVmExtensionPolicyList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/vmExtensionPolicies"
    };
    option (google.api.method_signature) = "project";
  }

  rpc Update(UpdateGlobalVmExtensionPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "global_vm_extension_policy_resource"
      patch: "/compute/v1/projects/{project}/global/vmExtensionPolicies/{global_vm_extension_policy}"
    };
    option (google.api.method_signature) = "project,global_vm_extension_policy,global_vm_extension_policy_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include HealthAggregationPolicy and RegionHealthAggregationPolicies (which exists in apiv1/computepb) if missing
if ! grep -q "message HealthAggregationPolicy" google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// The HealthAggregationPolicy message
message HealthAggregationPolicy {
  enum PolicyType {
    UNDEFINED_POLICY_TYPE = 0;
    BACKEND_SERVICE_POLICY = 415582023;
    DNS_PUBLIC_IP_POLICY = 366354794;
  }
  optional string creation_timestamp = 30525366;
  optional string description = 422937596;
  optional string fingerprint = 234678500;
  optional uint32 healthy_percent_threshold = 72242895;
  optional uint64 id = 3355;
  optional string kind = 3292052;
  optional uint32 min_healthy_threshold = 132310940;
  optional string name = 3373707;
  optional string policy_type = 18158119;
  optional string region = 138946292;
  optional string self_link = 456214797;
  optional string self_link_with_id = 44520962;
}

message DeleteRegionHealthAggregationPolicyRequest {
  string health_aggregation_policy = 240314354 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message GetRegionHealthAggregationPolicyRequest {
  string health_aggregation_policy = 240314354 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
}

message InsertRegionHealthAggregationPolicyRequest {
  HealthAggregationPolicy health_aggregation_policy_resource = 293526971 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message PatchRegionHealthAggregationPolicyRequest {
  string health_aggregation_policy = 240314354 [(google.api.field_behavior) = REQUIRED];
  HealthAggregationPolicy health_aggregation_policy_resource = 293526971 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message ListRegionHealthAggregationPoliciesRequest {
  optional string filter = 3361206;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

message HealthAggregationPolicyList {
  optional string id = 3355;
  repeated HealthAggregationPolicy items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  optional Warning warning = 50704284;
}

message TestIamPermissionsRegionHealthAggregationPolicyRequest {
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  string resource = 195806222 [(google.api.field_behavior) = REQUIRED];
  TestPermissionsRequest test_permissions_request_resource = 439214758 [(google.api.field_behavior) = REQUIRED];
}

service RegionHealthAggregationPolicies {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteRegionHealthAggregationPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies/{health_aggregation_policy}"
    };
    option (google.api.method_signature) = "project,region,health_aggregation_policy";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc Get(GetRegionHealthAggregationPolicyRequest) returns (HealthAggregationPolicy) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies/{health_aggregation_policy}"
    };
    option (google.api.method_signature) = "project,region,health_aggregation_policy";
  }

  rpc Insert(InsertRegionHealthAggregationPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "health_aggregation_policy_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies"
    };
    option (google.api.method_signature) = "project,region,health_aggregation_policy_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc List(ListRegionHealthAggregationPoliciesRequest) returns (HealthAggregationPolicyList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies"
    };
    option (google.api.method_signature) = "project,region";
  }

  rpc Patch(PatchRegionHealthAggregationPolicyRequest) returns (Operation) {
    option (google.api.http) = {
      body: "health_aggregation_policy_resource"
      patch: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies/{health_aggregation_policy}"
    };
    option (google.api.method_signature) = "project,region,health_aggregation_policy,health_aggregation_policy_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc TestIamPermissions(TestIamPermissionsRegionHealthAggregationPolicyRequest) returns (TestPermissionsResponse) {
    option (google.api.http) = {
      body: "test_permissions_request_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/healthAggregationPolicies/{resource}/testIamPermissions"
    };
    option (google.api.method_signature) = "project,region,resource,test_permissions_request_resource";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include HealthSource and RegionHealthSources (which exists in apiv1/computepb) if missing
if ! grep -q "message HealthSource " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// The HealthSource message
message HealthSource {
  enum SourceType {
    UNDEFINED_SOURCE_TYPE = 0;
    BACKEND_SERVICE = 285792202;
  }
  optional string creation_timestamp = 30525366;
  optional string description = 422937596;
  optional string fingerprint = 234678500;
  optional string health_aggregation_policy = 240314354;
  optional uint64 id = 3355;
  optional string kind = 3292052;
  optional string name = 3373707;
  optional string region = 138946292;
  optional string self_link = 456214797;
  optional string self_link_with_id = 44520962;
  optional string source_type = 452245726;
  repeated string sources = 125606840;
}

message DeleteRegionHealthSourceRequest {
  string health_source = 376521566 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message GetRegionHealthSourceRequest {
  string health_source = 376521566 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
}

message InsertRegionHealthSourceRequest {
  HealthSource health_source_resource = 357735375 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message PatchRegionHealthSourceRequest {
  string health_source = 376521566 [(google.api.field_behavior) = REQUIRED];
  HealthSource health_source_resource = 357735375 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message ListRegionHealthSourcesRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

message HealthSourceList {
  optional string id = 3355;
  repeated HealthSource items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  optional Warning warning = 50704284;
}

message TestIamPermissionsRegionHealthSourceRequest {
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  string resource = 195806222 [(google.api.field_behavior) = REQUIRED];
  TestPermissionsRequest test_permissions_request_resource = 439214758 [(google.api.field_behavior) = REQUIRED];
}

service RegionHealthSources {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteRegionHealthSourceRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/regions/{region}/healthSources/{health_source}"
    };
    option (google.api.method_signature) = "project,region,health_source";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc Get(GetRegionHealthSourceRequest) returns (HealthSource) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/healthSources/{health_source}"
    };
    option (google.api.method_signature) = "project,region,health_source";
  }

  rpc Insert(InsertRegionHealthSourceRequest) returns (Operation) {
    option (google.api.http) = {
      body: "health_source_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/healthSources"
    };
    option (google.api.method_signature) = "project,region,health_source_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc List(ListRegionHealthSourcesRequest) returns (HealthSourceList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/healthSources"
    };
    option (google.api.method_signature) = "project,region";
  }

  rpc Patch(PatchRegionHealthSourceRequest) returns (Operation) {
    option (google.api.http) = {
      body: "health_source_resource"
      patch: "/compute/v1/projects/{project}/regions/{region}/healthSources/{health_source}"
    };
    option (google.api.method_signature) = "project,region,health_source,health_source_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc TestIamPermissions(TestIamPermissionsRegionHealthSourceRequest) returns (TestPermissionsResponse) {
    option (google.api.http) = {
      body: "test_permissions_request_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/healthSources/{resource}/testIamPermissions"
    };
    option (google.api.method_signature) = "project,region,resource,test_permissions_request_resource";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include InstantSnapshotGroup (which exists in apiv1/computepb) if missing
if ! grep -q "message InstantSnapshotGroup " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<EOF

// Represents an InstantSnapshotGroup resource.
//
// An instant snapshot group is a set of instant snapshots that represents a
// point in time state of a consistency group.
message InstantSnapshotGroup {
  enum Status {
    UNDEFINED_STATUS = 0;
    CREATING = 455564985;
    DELETING = 528602024;
    FAILED = 455706685;
    INVALID = 530283991;
    READY = 77848963;
    UNKNOWN = 433141802;
  }

  // Output only. [Output Only] Creation timestamp in RFC3339 text format.
  optional string creation_timestamp = 30525366;

  // Optional. An optional description of this resource. Provide this property when you create the resource.
  optional string description = 422937596;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is defined by the server.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Always compute#instantSnapshotGroup for InstantSnapshotGroup resources.
  optional string kind = 3292052;

  // Identifier. Name of the resource; provided by the client when the resource is created.
  // The name must be 1-63 characters long, and comply with RFC1035.
  // Specifically, the name must be 1-63 characters long and match the regular
  // expression \`[a-z]([-a-z0-9]*[a-z0-9])?\` which means the first
  // character must be a lowercase letter, and all following characters must be
  // a dash, lowercase letter, or digit, except the last character, which cannot
  // be a dash.
  optional string name = 3373707;

  // Output only. [Output Only] URL of the region where the instant snapshot group resides.
  // You must specify this field as part of the HTTP request URL. It is
  // not settable as a field in the request body.
  optional string region = 138946292;

  optional InstantSnapshotGroupResourceStatus resource_status = 249429315;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Server-defined URL for this resource's resource id.
  optional string self_link_with_id = 44520962;

  optional string source_consistency_group = 531359348;

  // Output only. [Output Only] Check the Status enum for the list of possible values.
  optional string status = 181260274;

  // Output only. [Output Only] URL of the zone where the instant snapshot group resides.
  // You must specify this field as part of the HTTP request URL. It is
  // not settable as a field in the request body.
  optional string zone = 3744684;
}

message InstantSnapshotGroupParameters {
  // The source instant snapshot group used to create disks. You can provide
  // this as a partial or full URL to the resource. For example, the following
  // are valid values:
  //
  //   - https://www.googleapis.com/compute/v1/projects/project/zones/zone/instantSnapshotGroups/instantSnapshotGroup
  //   - projects/project/zones/zone/instantSnapshotGroups/instantSnapshotGroup
  //   - zones/zone/instantSnapshotGroups/instantSnapshotGroup
  optional string source_instant_snapshot_group = 525991686;
}

message InstantSnapshotGroupResourceStatus {
  // Output only. [Output Only]
  optional string consistency_membership_resolution_time = 346675870;

  // Output only. [Output Only]
  optional InstantSnapshotGroupSourceInfo source_info = 451907154;
}

message InstantSnapshotGroupSourceInfo {
  optional string consistency_group = 508183960;
  optional string consistency_group_id = 85599522;
}

message ListInstantSnapshotGroups {
  optional string etag = 3123477;
  optional string id = 3355;
  repeated InstantSnapshotGroup items = 100526016;
  optional string kind = 3292052;
  optional string next_page_token = 79797525;
  optional string self_link = 456214797;
  repeated string unreachables = 243372063;
  optional Warning warning = 50704284;
}

message DeleteInstantSnapshotGroupRequest {
  string instant_snapshot_group = 223180386 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

message GetInstantSnapshotGroupRequest {
  string instant_snapshot_group = 223180386 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string zone = 3744684 [(google.api.field_behavior) = REQUIRED];
}

message InsertInstantSnapshotGroupRequest {
  InstantSnapshotGroup instant_snapshot_group_resource = 145067339 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  optional string request_id = 37109963;
  optional string source_consistency_group = 531359348;
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

message ListInstantSnapshotGroupsRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
  string zone = 3744684 [(google.api.field_behavior) = REQUIRED];
}

service InstantSnapshotGroups {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteInstantSnapshotGroupRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/zones/{zone}/instantSnapshotGroups/{instant_snapshot_group}"
    };
    option (google.api.method_signature) = "project,zone,instant_snapshot_group";
    option (google.cloud.operation_service) = "ZoneOperations";
  }

  rpc Get(GetInstantSnapshotGroupRequest) returns (InstantSnapshotGroup) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/zones/{zone}/instantSnapshotGroups/{instant_snapshot_group}"
    };
    option (google.api.method_signature) = "project,zone,instant_snapshot_group";
  }

  rpc Insert(InsertInstantSnapshotGroupRequest) returns (Operation) {
    option (google.api.http) = {
      body: "instant_snapshot_group_resource"
      post: "/compute/v1/projects/{project}/zones/{zone}/instantSnapshotGroups"
    };
    option (google.api.method_signature) = "project,zone,instant_snapshot_group_resource";
    option (google.cloud.operation_service) = "ZoneOperations";
  }

  rpc List(ListInstantSnapshotGroupsRequest) returns (ListInstantSnapshotGroups) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/zones/{zone}/instantSnapshotGroups"
    };
    option (google.api.method_signature) = "project,zone";
  }
}

message DeleteRegionInstantSnapshotGroupRequest {
  string instant_snapshot_group = 223180386 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
}

message GetRegionInstantSnapshotGroupRequest {
  string instant_snapshot_group = 223180386 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
}

message InsertRegionInstantSnapshotGroupRequest {
  InstantSnapshotGroup instant_snapshot_group_resource = 145067339 [(google.api.field_behavior) = REQUIRED];
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];
  optional string request_id = 37109963;
  optional string source_consistency_group = 531359348;
}

message ListRegionInstantSnapshotGroupsRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

service RegionInstantSnapshotGroups {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  rpc Delete(DeleteRegionInstantSnapshotGroupRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/regions/{region}/instantSnapshotGroups/{instant_snapshot_group}"
    };
    option (google.api.method_signature) = "project,region,instant_snapshot_group";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc Get(GetRegionInstantSnapshotGroupRequest) returns (InstantSnapshotGroup) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/instantSnapshotGroups/{instant_snapshot_group}"
    };
    option (google.api.method_signature) = "project,region,instant_snapshot_group";
  }

  rpc Insert(InsertRegionInstantSnapshotGroupRequest) returns (Operation) {
    option (google.api.http) = {
      body: "instant_snapshot_group_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/instantSnapshotGroups"
    };
    option (google.api.method_signature) = "project,region,instant_snapshot_group_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc List(ListRegionInstantSnapshotGroupsRequest) returns (ListInstantSnapshotGroups) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/instantSnapshotGroups"
    };
    option (google.api.method_signature) = "project,region";
  }
}
EOF
fi


# Patch compute v1 compute.proto to include RolloutPlan and RolloutPlans if missing
if ! grep -q "message RolloutPlan " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// A request message for RolloutPlans.Delete. See the method description for details.
message DeleteRolloutPlanRequest {
  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

  // Name of the RolloutPlan resource to delete.
  string rollout_plan = 459057399 [(google.api.field_behavior) = REQUIRED];

}

// A request message for RolloutPlans.Get. See the method description for details.
message GetRolloutPlanRequest {
  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the persistent rollout plan to return.
  string rollout_plan = 459057399 [(google.api.field_behavior) = REQUIRED];

}

// A request message for RolloutPlans.Insert. See the method description for details.
message InsertRolloutPlanRequest {
  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

  // The body resource for this request
  RolloutPlan rollout_plan_resource = 38629974 [(google.api.field_behavior) = REQUIRED];

}

// A request message for RolloutPlans.List. See the method description for details.
message ListRolloutPlansRequest {
  // A filter expression that filters resources listed in the response. Most
  // Compute resources support two types of filter expressions:
  // expressions that support regular expressions and expressions that follow
  // API improvement proposal AIP-160.
  // These two types of filter expressions cannot be mixed in one request.
  //
  // If you want to use AIP-160, your expression must specify the field name, an
  // operator, and the value that you want to use for filtering. The value
  // must be a string, a number, or a boolean. The operator
  // must be either `=`, `!=`, `>`, `<`, `<=`, `>=` or `:`.
  //
  // For example, if you are filtering Compute Engine instances, you can
  // exclude instances named `example-instance` by specifying
  // `name != example-instance`.
  //
  // The `:*` comparison can be used to test whether a key has been defined.
  // For example, to find all objects with `owner` label use:
  // ```
  // labels.owner:*
  // ```
  //
  // You can also filter nested fields. For example, you could specify
  // `scheduling.automaticRestart = false` to include instances only
  // if they are not scheduled for automatic restarts. You can use filtering
  // on nested fields to filter based onresource labels.
  //
  // To filter on multiple expressions, provide each separate expression within
  // parentheses. For example:
  // ```
  // (scheduling.automaticRestart = true)
  // (cpuPlatform = "Intel Skylake")
  // ```
  // By default, each expression is an `AND` expression. However, you
  // can include `AND` and `OR` expressions explicitly.
  // For example:
  // ```
  // (cpuPlatform = "Intel Skylake") OR
  // (cpuPlatform = "Intel Broadwell") AND
  // (scheduling.automaticRestart = true)
  // ```
  //
  // If you want to use a regular expression, use the `eq` (equal) or `ne`
  // (not equal) operator against a single un-parenthesized expression with or
  // without quotes or against multiple parenthesized expressions. Examples:
  //
  // `fieldname eq unquoted literal`
  // `fieldname eq 'single quoted literal'`
  // `fieldname eq "double quoted literal"`
  // `(fieldname1 eq literal) (fieldname2 ne "literal")`
  //
  // The literal value is interpreted as a regular expression using GoogleRE2 library syntax.
  // The literal value must match the entire field.
  //
  // For example, to filter for instances that do not end with name "instance",
  // you would use `name ne .*instance`.
  //
  // You cannot combine constraints on multiple fields using regular
  // expressions.
  optional string filter = 336120696;

  // The maximum number of results per page that should be returned.
  // If the number of available results is larger than `maxResults`,
  // Compute Engine returns a `nextPageToken` that can be used to get
  // the next page of results in subsequent list requests. Acceptable values are
  // `0` to `500`, inclusive. (Default: `500`)
  optional uint32 max_results = 54715419;

  // Sorts list results by a certain order. By default, results
  // are returned in alphanumerical order based on the resource name.
  //
  // You can also sort results in descending order based on the creation
  // timestamp using `orderBy="creationTimestamp desc"`. This sorts
  // results based on the `creationTimestamp` field in
  // reverse chronological order (newest result first). Use this to sort
  // resources like operations so that the newest operation is returned first.
  //
  // Currently, only sorting by `name` or
  // `creationTimestamp desc` is supported.
  optional string order_by = 160562920;

  // Specifies a page token to use. Set `pageToken` to the
  // `nextPageToken` returned by a previous list request to get
  // the next page of results.
  optional string page_token = 19994697;

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Opt-in for partial success behavior which provides partial results in case
  // of failure. The default value is false.
  //
  // For example, when partial success behavior is enabled, aggregatedList for a
  // single zone scope either returns all resources in the zone or no resources,
  // with an error code.
  optional bool return_partial_success = 517198390;

}

// RolloutPlan resource.
//
// A RolloutPlan is the customer-defined strategy to divide a large-scale change
// into smaller increments, referred to as "waves". Each wave targets a specific
// portion of the overall affected area and defines criteria that must be met
// before progressing to the subsequent wave.
message RolloutPlan {
  // The location scope of the rollout plan. If not specified, the location
  // scope is considered as ZONAL.
  enum LocationScope {
    // A value indicating that the enum field is not set.
    UNDEFINED_LOCATION_SCOPE = 0;

    // Unspecified value. Considered as ZONAL.
    LOCATION_SCOPE_UNSPECIFIED = 416410498;

    // Regional scope.
    REGIONAL = 92288543;

    // Zonal scope.
    ZONAL = 85547428;

  }

  // Output only. [Output Only] Creation timestamp inRFC3339
  // text format.
  optional string creation_timestamp = 30525366;

  // An optional description of this resource. Provide this property when you
  // create the resource.
  optional string description = 422937596;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is
  // defined by the server.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Always compute#rolloutPlan
  // for rolloutPlans.
  optional string kind = 3292052;

  // The location scope of the rollout plan. If not specified, the location
  // scope is considered as ZONAL.
  // Check the LocationScope enum for the list of possible values.
  optional string location_scope = 138667338;

  // Name of the resource. Provided by the client when the resource is created.
  // The name must be 1-63 characters long, and comply withRFC1035.
  // Specifically, the name must be 1-63 characters long and match the regular
  // expression `[a-z]([-a-z0-9]*[a-z0-9])?`
  // which means the first character must be a lowercase letter, and all
  // following characters must be a dash, lowercase letter, or digit, except
  // the last character, which cannot be a dash.
  optional string name = 3373707;

  // Output only. [Output Only] Server-defined fully-qualified URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Server-defined URL for this resource's resource id.
  optional string self_link_with_id = 44520962;

  // Required. The waves included in this rollout plan.
  repeated RolloutPlanWave waves = 112905370;

}

// A single wave in a rollout plan.
message RolloutPlanWave {
  // Optional. The display name of this wave of the rollout plan.
  optional string display_name = 4473832;

  // Output only. The wave number.
  optional int64 number = 39377737;

  // Optional. The orchestration options for this wave.
  optional RolloutPlanWaveOrchestrationOptions orchestration_options = 93218464;

  // Required. The selectors for this wave. There is a logical AND between each selector
  // defined in a wave, so a resource must satisfy the criteria of *all* the
  // specified selectors to be in scope for the wave.
  repeated RolloutPlanWaveSelector selectors = 431523956;

  // Required. The validation to be performed at the end of this wave.
  optional RolloutPlanWaveValidation validation = 493308025;

}

// Options to control the pace of orchestration of a wave. These options are
// required only if the resource being rolled out follows the Orchestrated
// pattern.
message RolloutPlanWaveOrchestrationOptions {
  // Optional. Delays, if any, to be added between batches of projects. We allow
  // multiple Delays to be specified, letting users set separate delays
  // between batches of projects corresponding to different locations and
  // batches of projects corresponding to the same location.
  repeated RolloutPlanWaveOrchestrationOptionsDelay delays = 275150672;

  // Optional. Maximum number of locations to be orchestrated in parallel.
  optional int64 max_concurrent_locations = 493763281;

  // Optional. Maximum number of resources to be orchestrated per location in
  // parallel.
  optional int64 max_concurrent_resources_per_location = 178401246;

}

// Options to control the delay, if any, between batches of projects.
message RolloutPlanWaveOrchestrationOptionsDelay {
  // Optional. Controls whether the delay should only be added between batches of
  // projects corresponding to different locations, or also between
  // batches of projects corresponding to the same location.
  //
  // Must be set to DELIMITER_UNSPECIFIED if no delay is to be added.
  enum Delimiter {
    // A value indicating that the enum field is not set.
    UNDEFINED_DELIMITER = 0;

    // The delay will also be added between batches of projects
    // corresponding to the same location.
    DELIMITER_BATCH = 253390530;

    // The delay will only be added between batches of projects
    // corresponding to different locations.
    DELIMITER_LOCATION = 189398797;

    // No delay will be added between batches of projects. Processing will
    // continue with the next batch as soon as the previous batch of LROs
    // is done.
    DELIMITER_UNSPECIFIED = 372199615;

  }

  // Optional. Controls whether the specified duration is to be added at the end of
  // each batch, or if the total processing time for each batch will be
  // padded if needed to meet the specified duration.
  //
  // Must be set to TYPE_UNSPECIFIED if no delay is to be added.
  enum Type {
    // A value indicating that the enum field is not set.
    UNDEFINED_TYPE = 0;

    // The total processing time for each batch of projects will be padded
    // if needed to meet the specified delay duration.
    TYPE_MINIMUM = 234909673;

    // The specified delay will directly be added after each batch of
    // projects as specified by the delimiter.
    TYPE_OFFSET = 165747000;

    // No delay will be added between batches of projects. Processing will
    // continue with the next batch as soon as the previous batch of LROs
    // is done.
    TYPE_UNSPECIFIED = 437714322;

  }

  // Optional. Controls whether the delay should only be added between batches of
  // projects corresponding to different locations, or also between
  // batches of projects corresponding to the same location.
  //
  // Must be set to DELIMITER_UNSPECIFIED if no delay is to be added.
  // Check the Delimiter enum for the list of possible values.
  optional string delimiter = 286352903;

  // Optional. The duration of the delay, if any, to be added between batches of
  // projects. A zero duration corresponds to no delay.
  optional string duration = 155471252;

  // Optional. Controls whether the specified duration is to be added at the end of
  // each batch, or if the total processing time for each batch will be
  // padded if needed to meet the specified duration.
  //
  // Must be set to TYPE_UNSPECIFIED if no delay is to be added.
  // Check the Type enum for the list of possible values.
  optional string type = 3575610;

}

// A selector which specifies what resource(s) are included in a given wave.
message RolloutPlanWaveSelector {
  // Optional. Roll out to resources by Cloud locations.
  optional RolloutPlanWaveSelectorLocationSelector location_selector = 422273321;

  // Optional. Roll out to resources by Cloud Resource Manager resource hierarchy.
  optional RolloutPlanWaveSelectorResourceHierarchySelector resource_hierarchy_selector = 66779770;

}

// Roll out to resources by location.
message RolloutPlanWaveSelectorLocationSelector {
  // Optional. Example: "us-central1-a"
  repeated string included_locations = 78239643;

}

// Roll out to resources by Cloud Resource Manager resource hierarchy
// nodes such as projects, folders, orgs.
message RolloutPlanWaveSelectorResourceHierarchySelector {
  // Optional. Format: "folders/{folder_id}"
  repeated string included_folders = 372825410;

  // Optional. Format: "organizations/{organization_id}"
  repeated string included_organizations = 318362461;

  // Optional. Format: "projects/{project_id}"
  repeated string included_projects = 64232605;

}

// The validation to be performed before progressing to the next wave.
message RolloutPlanWaveValidation {
  // Optional. Metadata required if type = "time".
  optional RolloutPlanWaveValidationTimeBasedValidationMetadata time_based_validation_metadata = 69499575;

  // Required. The type of the validation. If a type of validation is associated with
  // a metadata object, the appropriate metadata field mapping to the
  // validation type must be provided in the validation message. Possible
  // values are in quotes below alongside an explanation:
  //   "manual": The system waits for an end-user approval API before
  //     progressing to the next wave.
  //   "time": The system waits for a user specified duration before
  //     progressing to the next wave. TimeBasedValidation must be provided.
  optional string type = 3575610;

}

// Metadata required if type = "time".
message RolloutPlanWaveValidationTimeBasedValidationMetadata {
  // Optional. The duration that the system waits in between waves. This wait starts
  // after all changes in the wave are rolled out.
  optional string wait_duration = 452313374;

}

// Contains a list of RolloutPlan resources.
message RolloutPlansListResponse {
  optional string etag = 3123477;

  // [Output Only] Unique identifier for the resource; defined by the server.
  optional string id = 3355;

  // A list of RolloutPlan resources.
  repeated RolloutPlan items = 100526016;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // Output only. [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Unreachable resources.
  // end_interface: MixerListResponseWithEtagBuilder
  repeated string unreachables = 243372063;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

// The RolloutPlans API.
service RolloutPlans {
  option (google.api.default_host) =
    "compute.googleapis.com";

  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Deletes a RolloutPlan.
  rpc Delete(DeleteRolloutPlanRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/global/rolloutPlans/{rollout_plan}"
    };
    option (google.api.method_signature) = "project,rollout_plan";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  // Gets details of a single project-scoped RolloutPlan.
  rpc Get(GetRolloutPlanRequest) returns (RolloutPlan) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/rolloutPlans/{rollout_plan}"
    };
    option (google.api.method_signature) = "project,rollout_plan";
  }

  // Creates a new RolloutPlan in a given project and location.
  rpc Insert(InsertRolloutPlanRequest) returns (Operation) {
    option (google.api.http) = {
      body: "rollout_plan_resource"
      post: "/compute/v1/projects/{project}/global/rolloutPlans"
    };
    option (google.api.method_signature) = "project,rollout_plan_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  // Lists RolloutPlans in a given project and location.
  rpc List(ListRolloutPlansRequest) returns (RolloutPlansListResponse) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/rolloutPlans"
    };
    option (google.api.method_signature) = "project";
  }

}
EOF
fi

# Patch compute v1 compute.proto to include CompositeHealthCheck and RegionCompositeHealthChecks if missing
if ! grep -q "message CompositeHealthCheck " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// Represents a composite health check.
//
// A composite health check resource specifies the health source resources and
// the health destination resource to which the aggregated health result from
// the health source resources is delivered.
message CompositeHealthCheck {
  // Output only. [Output Only] Creation timestamp inRFC3339
  // text format.
  optional string creation_timestamp = 30525366;

  // An optional description of this resource. Provide this property when you
  // create the resource.
  optional string description = 422937596;

  // Fingerprint of this resource. A hash of the contents stored in this object.
  // This field is used in optimistic locking. This field will be ignored when
  // inserting a CompositeHealthCheck. An up-to-date fingerprint
  // must be provided in order to patch the CompositeHealthCheck; Otherwise,
  // the request will fail with error 412 conditionNotMet. To see
  // the latest fingerprint, make a get() request to retrieve the
  // CompositeHealthCheck.
  optional string fingerprint = 234678500;

  // URL to the destination resource. Must be set. Must be aForwardingRule. The ForwardingRule must have
  // load balancing scheme INTERNAL orINTERNAL_MANAGED and must be regional and in the same region
  // as the CompositeHealthCheck (cross-region deployment forINTERNAL_MANAGED is not supported). Can be mutated.
  optional string health_destination = 311098027;

  // URLs to the HealthSource resources whose results are AND'ed.
  // I.e. he aggregated result is is HEALTHY only if all sources
  // are HEALTHY. Must have at least 1. Must not have more than 10.
  // Must be regional and in the same region as theCompositeHealthCheck. Can be mutated.
  repeated string health_sources = 397879509;

  // Output only. [Output Only] A unique identifier for this resource type. The server
  // generates this identifier.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Alwayscompute#compositeHealthCheck for composite health checks.
  optional string kind = 3292052;

  // Name of the resource. Provided by the client when the resource is created.
  // The name must be 1-63 characters long, and comply withRFC1035.
  // Specifically, the name must be 1-63 characters long and match the regular
  // expression `[a-z]([-a-z0-9]*[a-z0-9])?` which means the first
  // character must be a lowercase letter, and all following characters must
  // be a dash, lowercase letter, or digit, except the last character, which
  // cannot be a dash.
  optional string name = 3373707;

  // Output only. [Output Only] URL of the region where the composite health check resides.
  // This field applies only to the regional resource. You must specify this
  // field as part of the HTTP request URL. It is not settable as a field in
  // the request body.
  optional string region = 138946292;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Server-defined URL with id for the resource.
  optional string self_link_with_id = 44520962;

}

// Contains a list of CompositeHealthChecksScopedList.
message CompositeHealthCheckAggregatedList {
  // [Output Only] Unique identifier for the resource; defined by the server.
  optional string id = 3355;

  // A list of CompositeHealthChecksScopedList resources.
  map<string, CompositeHealthChecksScopedList> items = 100526016;

  // Output only. Type of resource.
  optional string kind = 3292052;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // Output only. [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Unreachable resources.
  repeated string unreachables = 243372063;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

// Response message for RegionCompositeHealthChecks.GetHealth
message CompositeHealthCheckHealth {
  // Health state of the CompositeHealthCheck.
  enum HealthState {
    // A value indicating that the enum field is not set.
    UNDEFINED_HEALTH_STATE = 0;

    HEALTHY = 439801213;

    UNHEALTHY = 462118084;

    UNKNOWN = 433141802;

  }

  // Health sources and their corresponding health states.
  repeated CompositeHealthChecksGetHealthResponseHealthSourceHealth health_sources = 397879509;

  // Health state of the CompositeHealthCheck.
  // Check the HealthState enum for the list of possible values.
  optional string health_state = 324007150;

  // Output only. [Output Only] Type of resource. Alwayscompute#compositeHealthCheckHealth for the health of
  // composite health checks.
  optional string kind = 3292052;

}

//
message CompositeHealthCheckList {
  // [Output Only] Unique identifier for the resource; defined by the server.
  optional string id = 3355;

  // A list of CompositeHealthCheck resources.
  repeated CompositeHealthCheck items = 100526016;

  // Output only. [Output Only] Type of the resource. Alwayscompute#compositeHealthCheck for composite health checks.
  optional string kind = 3292052;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

//
message CompositeHealthChecksGetHealthResponseHealthSourceHealth {
  // Health state of the associated HealthSource resource.
  enum HealthState {
    // A value indicating that the enum field is not set.
    UNDEFINED_HEALTH_STATE = 0;

    HEALTHY = 439801213;

    UNHEALTHY = 462118084;

    UNKNOWN = 433141802;

  }

  // Health state of the associated HealthSource resource.
  // Check the HealthState enum for the list of possible values.
  optional string health_state = 324007150;

  // Fully qualified URL of the associated HealthSource resource.
  optional string source = 177235995;

}

//
message CompositeHealthChecksScopedList {
  // A list of CompositeHealthChecks contained in this scope.
  repeated CompositeHealthCheck composite_health_checks = 517891062;

  // Informational warning which replaces the list of composite health checks
  // when the list is empty.
  optional Warning warning = 50704284;

}

// A request message for RegionCompositeHealthChecks.AggregatedList. See the method description for details.
message AggregatedListRegionCompositeHealthChecksRequest {
  optional string filter = 336120696;
  optional bool include_all_scopes = 391327988;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
  optional int64 service_project_number = 316757497;
}

// A request message for RegionCompositeHealthChecks.Delete. See the method description for details.
message DeleteRegionCompositeHealthCheckRequest {
  // Name of the CompositeHealthCheck resource to delete.
  string composite_health_check = 466984989 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region scoping this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  optional string request_id = 37109963;
}

// A request message for RegionCompositeHealthChecks.GetHealth. See the method description for details.
message GetHealthRegionCompositeHealthCheckRequest {
  // Name of the CompositeHealthCheck resource to get health for.
  string composite_health_check = 466984989 [(google.api.field_behavior) = REQUIRED];

  // Name of the project scoping this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the region scoping this request.
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
}

// A request message for RegionCompositeHealthChecks.Get. See the method description for details.
message GetRegionCompositeHealthCheckRequest {
  // Name of the CompositeHealthCheck resource to return.
  string composite_health_check = 466984989 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the region scoping this request.
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
}

// A request message for RegionCompositeHealthChecks.Insert. See the method description for details.
message InsertRegionCompositeHealthCheckRequest {
  // The body resource for this request
  CompositeHealthCheck composite_health_check_resource = 132195824 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region scoping this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  optional string request_id = 37109963;
}

// A request message for RegionCompositeHealthChecks.List. See the method description for details.
message ListRegionCompositeHealthChecksRequest {
  optional string filter = 336120696;
  optional uint32 max_results = 54715419;
  optional string order_by = 160562920;
  optional string page_token = 19994697;
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];
  optional bool return_partial_success = 517198390;
}

// A request message for RegionCompositeHealthChecks.Patch. See the method description for details.
message PatchRegionCompositeHealthCheckRequest {
  // Name of the CompositeHealthCheck to update. The name
  // must be 1-63 characters long, and comply with RFC1035.
  string composite_health_check = 466984989 [(google.api.field_behavior) = REQUIRED];

  // The body resource for this request
  CompositeHealthCheck composite_health_check_resource = 132195824 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region scoping this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  optional string request_id = 37109963;
}

// A request message for RegionCompositeHealthChecks.TestIamPermissions. See the method description for details.
message TestIamPermissionsRegionCompositeHealthCheckRequest {
  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // The name of the region for this request.
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];

  // Name or id of the resource for this request.
  string resource = 195806222 [(google.api.field_behavior) = REQUIRED];

  // The body resource for this request
  TestPermissionsRequest test_permissions_request_resource = 439214758 [(google.api.field_behavior) = REQUIRED];
}

// The RegionCompositeHealthChecks API.
service RegionCompositeHealthChecks {
  option (google.api.default_host) =
    "compute.googleapis.com";

  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Retrieves the list of all CompositeHealthCheck resources (all
  // regional) available to the specified project.
  rpc AggregatedList(AggregatedListRegionCompositeHealthChecksRequest) returns (CompositeHealthCheckAggregatedList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/aggregated/compositeHealthChecks"
    };
    option (google.api.method_signature) = "project";
  }

  // Deletes the specified CompositeHealthCheck in the given region
  rpc Delete(DeleteRegionCompositeHealthCheckRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks/{composite_health_check}"
    };
    option (google.api.method_signature) = "project,region,composite_health_check";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  // Returns the specified CompositeHealthCheck resource in the given region.
  rpc Get(GetRegionCompositeHealthCheckRequest) returns (CompositeHealthCheck) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks/{composite_health_check}"
    };
    option (google.api.method_signature) = "project,region,composite_health_check";
  }

  // Gets the most recent health check results for this
  // regional CompositeHealthCheck.
  rpc GetHealth(GetHealthRegionCompositeHealthCheckRequest) returns (CompositeHealthCheckHealth) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks/{composite_health_check}/getHealth"
    };
    option (google.api.method_signature) = "project,region,composite_health_check";
  }

  // Create a CompositeHealthCheck in the specified project in the given region
  // using the parameters that are included in the request.
  rpc Insert(InsertRegionCompositeHealthCheckRequest) returns (Operation) {
    option (google.api.http) = {
      body: "composite_health_check_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks"
    };
    option (google.api.method_signature) = "project,region,composite_health_check_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  // Lists the CompositeHealthChecks for a project in the given region.
  rpc List(ListRegionCompositeHealthChecksRequest) returns (CompositeHealthCheckList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks"
    };
    option (google.api.method_signature) = "project,region";
  }

  // Updates the specified regional CompositeHealthCheck resource
  // with the data included in the request.  This method supportsPATCH
  // semantics and uses theJSON merge
  // patch format and processing rules.
  rpc Patch(PatchRegionCompositeHealthCheckRequest) returns (Operation) {
    option (google.api.http) = {
      body: "composite_health_check_resource"
      patch: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks/{composite_health_check}"
    };
    option (google.api.method_signature) = "project,region,composite_health_check,composite_health_check_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  // Returns permissions that a caller has on the specified resource.
  rpc TestIamPermissions(TestIamPermissionsRegionCompositeHealthCheckRequest) returns (TestPermissionsResponse) {
    option (google.api.http) = {
      body: "test_permissions_request_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/compositeHealthChecks/{resource}/testIamPermissions"
    };
    option (google.api.method_signature) = "project,region,resource,test_permissions_request_resource";
  }

}
EOF
fi

# Patch compute v1 compute.proto to include WireGroup and WireGroups (which exists in apiv1/computepb) if missing
if ! grep -q "message WireGroup " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// A pseudowire that connects two Interconnect connections.
message Wire {
  // Output only. [Output Only] Indicates whether the wire is enabled.
  // When false, the wire is disabled. When true and when the wire group of
  // the wire is also enabled, the wire is enabled. Defaults to true.
  optional bool admin_enabled = 445675089;

  // Output only. Wire endpoints are specific Interconnect connections.
  repeated WireEndpoint endpoints = 287085950;

  // Output only. [Output Only] A label that identifies the wire. The format of this label
  // combines the existing labels of the wire group endpoints and Interconnect
  // connections used by this wire in alphabetical order as follows:
  // `ENDPOINT_A+CONNECTION_A1,ENDPOINT_B+CONNECTION_B1`, where:
  //
  //    - ENDPOINT_A and ENDPOINT_B: are the labels
  //    that you entered as map keys when you specified the wire group endpoint
  //    objects.
  //    - CONNECTION_A1 and CONNECTION_B1: are the
  //    labels that you entered as map keys when you specified the wire group
  //    Interconnect objects.
  optional string label = 102727412;

  // Output only. [Output Only] Properties of the wire.
  optional WireProperties wire_properties = 303111469;

}

// Wire endpoints are specific Interconnect connections.
message WireEndpoint {
  optional string interconnect = 224601230;

  optional int32 vlan_tag = 514640574;

}


message WireGroup {
  // Indicates whether the wires in the wire group are enabled. When false, the
  // wires in the wire group are disabled. When true and when
  // there is simultaneously no wire-specific override of `adminEnabled` to
  // false, a given wire is enabled. Defaults to true.
  optional bool admin_enabled = 445675089;

  // Output only. [Output Only] Creation timestamp inRFC3339
  // text format.
  optional string creation_timestamp = 30525366;

  // An optional description of the wire group.
  optional string description = 422937596;

  // A map that contains the logical endpoints of the wire group. Specify
  // key-value pairs for the map as follows:
  //
  //    - Key: an RFC1035 user-specified label.
  //    - Value: an Endpoint object.
  map<string, WireGroupEndpoint> endpoints = 287085950;

  // Output only. [Output Only] The unique identifier for the resource type. The server
  // generates this identifier.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Alwayscompute#wireGroups for wire groups.
  optional string kind = 3292052;

  // Name of the resource. Provided by the client when the resource is created.
  // The name must be 1-63 characters long, and comply withRFC1035.
  // Specifically, the name must be 1-63 characters long and match the regular
  // expression `[a-z]([-a-z0-9]*[a-z0-9])?` which means the first
  // character must be a lowercase letter, and all following characters must
  // be a dash, lowercase letter, or digit, except the last character, which
  // cannot be a dash.
  optional string name = 3373707;

  // Output only. [Output Only] Indicates whether there are wire changes yet to be processed.
  optional bool reconciling = 432155787;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;

  // Output only. Topology details for the wire group configuration.
  optional WireGroupTopology topology = 122274415;

  // Properties for all wires in the wire group.
  optional WireProperties wire_properties = 303111469;

  // Output only. The single/redundant wire(s) managed by the wire group.
  repeated Wire wires = 113139854;

}

// A logical endpoint for the wire group. An endpoint represents a metro that
// contains redundant Interconnect connections. A wire group is created
// between two endpoints.
message WireGroupEndpoint {
  // A map that contains the redundant Interconnect connections. Specify
  // key-value pairs for the map as follows:
  //
  //    - Key: an RFC1035 user-specified label.
  //    - Value: an Interconnect object.
  map<string, WireGroupEndpointInterconnect> interconnects = 520187301;

}

// The redundant Interconnect connections for this endpoint.
message WireGroupEndpointInterconnect {
  // Required. An Interconnect connection. You can specify the connection as
  // a partial or full URL. If the connection is in a different project from
  // the cross-site network, use a format that specifies the project. See
  // the following examples of partial and full URLs:
  //
  //
  //
  //       global/interconnects/NAME
  //
  //
  //        projects/PROJECT_ID/global/interconnects/NAME
  //
  //     -
  //       https://compute.googleapis.com/compute/projects/PROJECT_ID/global/interconnects/NAME
  optional string interconnect = 224601230;

  // Required. To configure the wire group for VLAN mode, enter a VLAN tag,
  // which is a number from `2` to `4093`. You can autoallocate a tag by
  // entering `0`. To configure the wire group for port mode, enter `-1`.
  // Review the following guidelines:
  //
  //    - A VLAN tag must be unique for an Interconnect connection across all
  //    attachments and wire groups.
  //    - Both endpoints of a wire must use the same VLAN tag value.
  //    - Single wire and redundant type wire groups must have only one
  //    VLAN tag.
  //    - Port mode pseudowires must have a single VLAN tag with a value of
  //    `-1` for both endpoints.
  //    - Box and cross type wire groups must have two VLAN tags. The first
  //    is for the same-zone pseudowire, and the second is for the cross-zone
  //    pseudowire.
  repeated int32 vlan_tags = 384601461;

}

// Response for the list request.
message WireGroupList {
  optional string etag = 3123477;

  // [Output Only] Unique identifier for the resource; defined by the server.
  optional string id = 3355;

  // A list of wire group resources.
  repeated WireGroup items = 100526016;

  // Output only. [Output Only] Type of the resource. Alwayscompute#wireGroups for wire groups.
  optional string kind = 3292052;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Unreachable resources.
  // end_interface: MixerListResponseWithEtagBuilder
  repeated string unreachables = 243372063;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

// Topology details for the wire group.
message WireGroupTopology {
  // Output only. Topology details for all endpoints in the wire group.
  repeated WireGroupTopologyEndpoint endpoints = 287085950;

}

// Topology details for a single wire group endpoint.
message WireGroupTopologyEndpoint {
  // Output only. The InterconnectLocation.city (metropolitan area designator) that all
  // interconnects are located in.
  optional string city = 3053931;

  // Output only. Endpoint label from the wire group.
  optional string label = 102727412;

}

// The properties of a wire.
message WireProperties {

  // The configuration of the bandwidth allocation, one of the following:
  //
  //    - ALLOCATE_PER_WIRE: configures a separate unmetered bandwidth allocation
  //    (and associated charges) for each wire in the group.
  //    - SHARED_WITH_WIRE_GROUP: this is the default behavior, which configures
  //    one unmetered bandwidth allocation for the wire group. The unmetered
  //    bandwidth is divided equally across each wire in the group, but dynamic
  //    throttling reallocates unused unmetered bandwidth from unused or underused
  //    wires to other wires in the group.
  enum BandwidthAllocation {
    // A value indicating that the enum field is not set.
    UNDEFINED_BANDWIDTH_ALLOCATION = 0;

    // Configures a separate unmetered bandwidth allocation (and associated
    // charges) for each wire in the group.
    ALLOCATE_PER_WIRE = 358730057;

    // This is the default behavior. Configures one unmetered bandwidth
    // allocation for the wire group. The unmetered bandwidth is divided equally
    // across each wire in the group, but dynamic throttling reallocates unused
    // unmetered bandwidth from unused or underused wires to other wires in the
    // group.
    SHARED_WITH_WIRE_GROUP = 286454628;

  }

  // Response when a fault is detected in a pseudowire:
  //
  //    - NONE: default.
  //    - DISABLE_PORT: set the port line protocol down when inline probes
  //    detect a fault. This setting is only permitted on port mode
  //    pseudowires.
  enum FaultResponse {
    // A value indicating that the enum field is not set.
    UNDEFINED_FAULT_RESPONSE = 0;

    // Set the port line protocol down when inline probes detect a fault. This
    // setting is only permitted on port mode pseudowires.
    DISABLE_PORT = 287086488;

    // Default.
    NONE = 2402104;

  }

  // The configuration of the bandwidth allocation, one of the following:
  //
  //    - ALLOCATE_PER_WIRE: configures a separate unmetered bandwidth allocation
  //    (and associated charges) for each wire in the group.
  //    - SHARED_WITH_WIRE_GROUP: this is the default behavior, which configures
  //    one unmetered bandwidth allocation for the wire group. The unmetered
  //    bandwidth is divided equally across each wire in the group, but dynamic
  //    throttling reallocates unused unmetered bandwidth from unused or underused
  //    wires to other wires in the group.
  // Check the BandwidthAllocation enum for the list of possible values.
  optional string bandwidth_allocation = 90651950;

  // The unmetered bandwidth in Gigabits per second, using decimal units. `10`
  // is 10 Gbps, `100` is 100 Gbps. The bandwidth must be greater than 0.
  optional int64 bandwidth_unmetered = 272650017;

  // Response when a fault is detected in a pseudowire:
  //
  //    - NONE: default.
  //    - DISABLE_PORT: set the port line protocol down when inline probes
  //    detect a fault. This setting is only permitted on port mode
  //    pseudowires.
  // Check the FaultResponse enum for the list of possible values.
  optional string fault_response = 353587646;

}

message DeleteWireGroupRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  // end_interface: MixerMutationRequestBuilder
  optional string request_id = 37109963;

  // Name of the wire group resource to delete.
  string wire_group = 122540613 [(google.api.field_behavior) = REQUIRED];

}

message GetWireGroupRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the wire group resource to return.
  string wire_group = 122540613 [(google.api.field_behavior) = REQUIRED];

}

message InsertWireGroupRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  // end_interface: MixerMutationRequestBuilder
  optional string request_id = 37109963;

  // [Input Only] Validate the new configuration, but don't create it.
  optional bool validate_only = 242744629;

  // The body resource for this request
  WireGroup wire_group_resource = 117104840 [(google.api.field_behavior) = REQUIRED];

}

message ListWireGroupsRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // A filter expression that filters resources listed in the response. Most
  // Compute resources support two types of filter expressions:
  // expressions that support regular expressions and expressions that follow
  // API improvement proposal AIP-160.
  // These two types of filter expressions cannot be mixed in one request.
  //
  // If you want to use AIP-160, your expression must specify the field name, an
  // operator, and the value that you want to use for filtering. The value
  // must be a string, a number, or a boolean. The operator
  // must be either `=`, `!=`, `>`, `<`, `<=`, `>=` or `:`.
  //
  // For example, if you are filtering Compute Engine instances, you can
  // exclude instances named `example-instance` by specifying
  // `name != example-instance`.
  //
  // The `:*` comparison can be used to test whether a key has been defined.
  // For example, to find all objects with `owner` label use:
  // ```
  // labels.owner:*
  // ```
  //
  // You can also filter nested fields. For example, you could specify
  // `scheduling.automaticRestart = false` to include instances only
  // if they are not scheduled for automatic restarts. You can use filtering
  // on nested fields to filter based onresource labels.
  //
  // To filter on multiple expressions, provide each separate expression within
  // parentheses. For example:
  // ```
  // (scheduling.automaticRestart = true)
  // (cpuPlatform = "Intel Skylake")
  // ```
  // By default, each expression is an `AND` expression. However, you
  // can include `AND` and `OR` expressions explicitly.
  // For example:
  // ```
  // (cpuPlatform = "Intel Skylake") OR
  // (cpuPlatform = "Intel Broadwell") AND
  // (scheduling.automaticRestart = true)
  // ```
  //
  // If you want to use a regular expression, use the `eq` (equal) or `ne`
  // (not equal) operator against a single un-parenthesized expression with or
  // without quotes or against multiple parenthesized expressions. Examples:
  //
  // `fieldname eq unquoted literal`
  // `fieldname eq 'single quoted literal'`
  // `fieldname eq "double quoted literal"`
  // `(fieldname1 eq literal) (fieldname2 ne "literal")`
  //
  // The literal value is interpreted as a regular expression using GoogleRE2 library syntax.
  // The literal value must match the entire field.
  //
  // For example, to filter for instances that do not end with name "instance",
  // you would use `name ne .*instance`.
  //
  // You cannot combine constraints on multiple fields using regular
  // expressions.
  optional string filter = 336120696;

  // The maximum number of results per page that should be returned.
  // If the number of available results is larger than `maxResults`,
  // Compute Engine returns a `nextPageToken` that can be used to get
  // the next page of results in subsequent list requests. Acceptable values are
  // `0` to `500`, inclusive. (Default: `500`)
  optional uint32 max_results = 54715419;

  // Sorts list results by a certain order. By default, results
  // are returned in alphanumerical order based on the resource name.
  //
  // You can also sort results in descending order based on the creation
  // timestamp using `orderBy="creationTimestamp desc"`. This sorts
  // results based on the `creationTimestamp` field in
  // reverse chronological order (newest result first). Use this to sort
  // resources like operations so that the newest operation is returned first.
  //
  // Currently, only sorting by `name` or
  // `creationTimestamp desc` is supported.
  optional string order_by = 160562920;

  // Specifies a page token to use. Set `pageToken` to the
  // `nextPageToken` returned by a previous list request to get
  // the next page of results.
  optional string page_token = 19994697;

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Opt-in for partial success behavior which provides partial results in case
  // of failure. The default value is false.
  //
  // For example, when partial success behavior is enabled, aggregatedList for a
  // single zone scope either returns all resources in the zone or no resources,
  // with an error code.
  optional bool return_partial_success = 517198390;

}

message PatchWireGroupRequest {
  string cross_site_network = 108192469 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  // end_interface: MixerMutationRequestBuilder
  optional string request_id = 37109963;

  // update_mask indicates fields to be updated as part of this request.
  optional string update_mask = 500079778;

  // [Input Only] Validate the new configuration, but don't update it.
  optional bool validate_only = 242744629;

  // Name of the WireGroups resource to patch.
  string wire_group = 122540613 [(google.api.field_behavior) = REQUIRED];

  // The body resource for this request
  WireGroup wire_group_resource = 117104840 [(google.api.field_behavior) = REQUIRED];

}

service WireGroups {
  option (google.api.default_host) =
    "compute.googleapis.com";

  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Deletes the specified wire group in the given scope.
  rpc Delete(DeleteWireGroupRequest) returns (Operation) {
    option (google.api.http) = {
      delete: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}/wireGroups/{wire_group}"
    };
    option (google.api.method_signature) = "project,cross_site_network,wire_group";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  // Gets the specified wire group resource in the given scope.
  rpc Get(GetWireGroupRequest) returns (WireGroup) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}/wireGroups/{wire_group}"
    };
    option (google.api.method_signature) = "project,cross_site_network,wire_group";
  }

  // Creates a wire group in the specified project in the given scope
  // using the parameters that are included in the request.
  rpc Insert(InsertWireGroupRequest) returns (Operation) {
    option (google.api.http) = {
      body: "wire_group_resource"
      post: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}/wireGroups"
    };
    option (google.api.method_signature) = "project,cross_site_network,wire_group_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

  // Lists the wire groups for a project in the given scope.
  rpc List(ListWireGroupsRequest) returns (WireGroupList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}/wireGroups"
    };
    option (google.api.method_signature) = "project,cross_site_network";
  }

  // Updates the specified wire group resource with the data included in the
  // request. This method supportsPATCH
  // semantics and usesJSON merge
  // patch format and processing rules.
  rpc Patch(PatchWireGroupRequest) returns (Operation) {
    option (google.api.http) = {
      body: "wire_group_resource"
      patch: "/compute/v1/projects/{project}/global/crossSiteNetworks/{cross_site_network}/wireGroups/{wire_group}"
    };
    option (google.api.method_signature) = "project,cross_site_network,wire_group,wire_group_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

}
EOF
fi

# Patch compute v1 compute.proto to include PreviewFeature and PreviewFeatures (which exists in apiv1/computepb) if missing
if ! grep -q "message PreviewFeature " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// Represents a whole or partial calendar date.
message Date {
  optional int32 day = 99228;
  optional int32 month = 104080000;
  optional int32 year = 3704893;
}

// A request message for PreviewFeatures.Get. See the method description for details.
message GetPreviewFeatureRequest {
  // Name of the PreviewFeature for this request.
  string preview_feature = 454999423 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

}

// A request message for PreviewFeatures.List. See the method description for details.
message ListPreviewFeaturesRequest {
  // A filter expression that filters resources listed in the response. Most
  // Compute resources support two types of filter expressions:
  // expressions that support regular expressions and expressions that follow
  // API improvement proposal AIP-160.
  // These two types of filter expressions cannot be mixed in one request.
  //
  // If you want to use AIP-160, your expression must specify the field name, an
  // operator, and the value that you want to use for filtering. The value
  // must be a string, a number, or a boolean. The operator
  // must be either `=`, `!=`, `>`, `<`, `<=`, `>=` or `:`.
  //
  // For example, if you are filtering Compute Engine instances, you can
  // exclude instances named `example-instance` by specifying
  // `name != example-instance`.
  //
  // The `:*` comparison can be used to test whether a key has been defined.
  // For example, to find all objects with `owner` label use:
  // ```
  // labels.owner:*
  // ```
  //
  // You can also filter nested fields. For example, you could specify
  // `scheduling.automaticRestart = false` to include instances only
  // if they are not scheduled for automatic restarts. You can use filtering
  // on nested fields to filter based onresource labels.
  //
  // To filter on multiple expressions, provide each separate expression within
  // parentheses. For example:
  // ```
  // (scheduling.automaticRestart = true)
  // (cpuPlatform = "Intel Skylake")
  // ```
  // By default, each expression is an `AND` expression. However, you
  // can include `AND` and `OR` expressions explicitly.
  // For example:
  // ```
  // (cpuPlatform = "Intel Skylake") OR
  // (cpuPlatform = "Intel Broadwell") AND
  // (scheduling.automaticRestart = true)
  // ```
  //
  // If you want to use a regular expression, use the `eq` (equal) or `ne`
  // (not equal) operator against a single un-parenthesized expression with or
  // without quotes or against multiple parenthesized expressions. Examples:
  //
  // `fieldname eq unquoted literal`
  // `fieldname eq 'single quoted literal'`
  // `fieldname eq "double quoted literal"`
  // `(fieldname1 eq literal) (fieldname2 ne "literal")`
  //
  // The literal value is interpreted as a regular expression using GoogleRE2 library syntax.
  // The literal value must match the entire field.
  //
  // For example, to filter for instances that do not end with name "instance",
  // you would use `name ne .*instance`.
  //
  // You cannot combine constraints on multiple fields using regular
  // expressions.
  optional string filter = 336120696;

  // The maximum number of results per page that should be returned.
  // If the number of available results is larger than `maxResults`,
  // Compute Engine returns a `nextPageToken` that can be used to get
  // the next page of results in subsequent list requests. Acceptable values are
  // `0` to `500`, inclusive. (Default: `500`)
  optional uint32 max_results = 54715419;

  // Sorts list results by a certain order. By default, results
  // are returned in alphanumerical order based on the resource name.
  //
  // You can also sort results in descending order based on the creation
  // timestamp using `orderBy="creationTimestamp desc"`. This sorts
  // results based on the `creationTimestamp` field in
  // reverse chronological order (newest result first). Use this to sort
  // resources like operations so that the newest operation is returned first.
  //
  // Currently, only sorting by `name` or
  // `creationTimestamp desc` is supported.
  optional string order_by = 160562920;

  // Specifies a page token to use. Set `pageToken` to the
  // `nextPageToken` returned by a previous list request to get
  // the next page of results.
  optional string page_token = 19994697;

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Opt-in for partial success behavior which provides partial results in case
  // of failure. The default value is false.
  //
  // For example, when partial success behavior is enabled, aggregatedList for a
  // single zone scope either returns all resources in the zone or no resources,
  // with an error code.
  optional bool return_partial_success = 517198390;

}

// Represents a single Google Compute Engine preview feature.
message PreviewFeature {
  // Specifies whether the feature is enabled or disabled.
  enum ActivationStatus {
    // A value indicating that the enum field is not set.
    UNDEFINED_ACTIVATION_STATUS = 0;

    ACTIVATION_STATE_UNSPECIFIED = 632160;

    DISABLED = 516696700;

    ENABLED = 182130465;

  }

  // Specifies whether the feature is enabled or disabled.
  // Check the ActivationStatus enum for the list of possible values.
  optional string activation_status = 71960379;

  // Output only. [Output Only] Creation timestamp inRFC3339
  // text format.
  optional string creation_timestamp = 30525366;

  // Output only. [Output Only] Description of the feature.
  optional string description = 422937596;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is
  // defined by the server.
  optional uint64 id = 3355;

  // Output only. [Output only] The type of the feature. Always "compute#previewFeature" for
  // preview features.
  optional string kind = 3292052;

  // Name of the feature.
  optional string name = 3373707;

  // Rollout operation of the feature.
  optional PreviewFeatureRolloutOperation rollout_operation = 486746201;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;

  // Output only. [Output only] Status of the feature.
  optional PreviewFeatureStatus status = 181260274;

}

//
message PreviewFeatureList {
  optional string etag = 3123477;

  // [Output Only] Unique identifier for the resource; defined by the server.
  optional string id = 3355;

  // A list of PreviewFeature resources.
  repeated PreviewFeature items = 100526016;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // Output only. [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Unreachable resources.
  // end_interface: MixerListResponseWithEtagBuilder
  repeated string unreachables = 243372063;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

// Represents the rollout operation
message PreviewFeatureRolloutOperation {
  // Input only. The input for the rollout operation.
  optional PreviewFeatureRolloutOperationRolloutInput rollout_input = 265745340;

}

// Represents the input for the rollout operation.
message PreviewFeatureRolloutOperationRolloutInput {
  // Predefined rollout plan.
  enum PredefinedRolloutPlan {
    // A value indicating that the enum field is not set.
    UNDEFINED_PREDEFINED_ROLLOUT_PLAN = 0;

    ROLLOUT_PLAN_FAST_ROLLOUT = 167808726;

    ROLLOUT_PLAN_TWO_DAY_ROLLOUT = 349866771;

    ROLLOUT_PLAN_UNSPECIFIED = 144511983;

  }

  // The name of the rollout plan
  // Ex.
  // organizations//locations/global/rolloutPlans/
  // Ex.
  // folders//locations/global/rolloutPlans/
  // Ex.
  // projects//locations/global/rolloutPlans/.
  optional string name = 3373707;

  // Predefined rollout plan.
  // Check the PredefinedRolloutPlan enum for the list of possible values.
  optional string predefined_rollout_plan = 364023440;

}

// [Output Only] The status of the feature.
message PreviewFeatureStatus {
  // Output only. [Output Only] The description of the feature.
  optional string description = 422937596;

  // Output only. [Output Only] Link to the public documentation for the feature.
  optional string help_link = 223410744;

  optional PreviewFeatureStatusReleaseStatus release_status = 508026666;

}

// [Output Only] The release status of the feature.
message PreviewFeatureStatusReleaseStatus {
  // Output only. [Output Only] The stage of the feature.
  enum Stage {
    // A value indicating that the enum field is not set.
    UNDEFINED_STAGE = 0;

    DEPRECATED = 463360435;

    GA = 2266;

    PREVIEW = 399798184;

    STAGE_UNSPECIFIED = 63695670;

  }

  // Output only. [Output Only] The stage of the feature.
  // Check the Stage enum for the list of possible values.
  optional string stage = 109757182;

  // Output only. The last date when a feature transitioned between ReleaseStatuses.
  optional Date update_date = 499811684;

}

// A request message for PreviewFeatures.Update. See the method description for details.
message UpdatePreviewFeatureRequest {
  // Name of the PreviewFeature for this request.
  string preview_feature = 454999423 [(google.api.field_behavior) = REQUIRED];

  // The body resource for this request
  PreviewFeature preview_feature_resource = 10876622 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

}

// The PreviewFeatures API.
service PreviewFeatures {
  option (google.api.default_host) =
    "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Returns the details of the given PreviewFeature.
  rpc Get(GetPreviewFeatureRequest) returns (PreviewFeature) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/previewFeatures/{preview_feature}"
    };
    option (google.api.method_signature) = "project,preview_feature";
  }

  // Returns the details of the given PreviewFeature.
  rpc List(ListPreviewFeaturesRequest) returns (PreviewFeatureList) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/previewFeatures"
    };
    option (google.api.method_signature) = "project";
  }

  // Patches the given PreviewFeature. This method is used to enable or disable
  // a PreviewFeature.
  rpc Update(UpdatePreviewFeatureRequest) returns (Operation) {
    option (google.api.http) = {
      body: "preview_feature_resource"
      patch: "/compute/v1/projects/{project}/global/previewFeatures/{preview_feature}"
    };
    option (google.api.method_signature) = "project,preview_feature,preview_feature_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }

}
EOF
fi

# Patch compute v1 compute.proto to include GlobalFrontendSettings and GlobalFrontendSettingsService (which exists in discovery) if missing
if ! grep -q "message GlobalFrontendSettings " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// Represents the Global Frontend Bundle settings for a single project.
message GlobalFrontendSettings {
  // Customer-settable bundle type.
  enum BundleType {
    // A value indicating that the enum field is not set.
    UNDEFINED_BUNDLE_TYPE = 0;

    // Bundling is not active.
    BUNDLE_TYPE_UNSPECIFIED = 232016236;

    // Standard Global Frontend bundle.
    GLOBAL_FRONT_END = 48434685;

    // Ala Carte mode.
    INDIVIDUAL = 369805441;
  }

  // Customer-settable bundle type.
  // Check the BundleType enum for the list of possible values.
  optional string bundle_type = 286595562;

  // Output only. [Output Only] Creation timestamp in RFC3339 text format.
  optional string creation_timestamp = 30525366;

  // Output only. [Output Only] An optional description of this resource.
  optional string description = 422937596;

  // Output only. For optimistic locking.
  optional string etag = 3123477;

  // Output only. [Output Only] The unique identifier for the resource. This identifier is defined by the server.
  optional uint64 id = 3355;

  // Output only. [Output Only] Type of the resource. Always compute#globalFrontendSettings for global frontend settings.
  optional string kind = 3292052;

  // Output only. [Output Only] Name of the resource.
  optional string name = 3373707;

  // Output only. [Output Only] Server-defined URL for the resource.
  optional string self_link = 456214797;
}

message GetGlobalFrontendSettingRequest {
  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];
}

message PatchGlobalFrontendSettingRequest {
  // The body resource for this request
  GlobalFrontendSettings global_frontend_settings_resource = 502283281 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so that if you must retry your request, the server will know to ignore the request if it has already been completed.
  optional string request_id = 37109963;

  // update_mask indicates fields to be updated as part of this request.
  optional string update_mask = 500078867;
}

// The GlobalFrontendSettings API.
service GlobalFrontendSettingsService {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Gets the Global Frontend Billing Bundle Settings for a project.
  rpc Get(GetGlobalFrontendSettingRequest) returns (GlobalFrontendSettings) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/global/globalFrontendSettings"
    };
    option (google.api.method_signature) = "project";
  }

  // Updates the Global Frontend Billing Bundle Settings for a project.
  rpc Patch(PatchGlobalFrontendSettingRequest) returns (Operation) {
    option (google.api.http) = {
      body: "global_frontend_settings_resource"
      patch: "/compute/v1/projects/{project}/global/globalFrontendSettings"
    };
    option (google.api.method_signature) = "project,global_frontend_settings_resource";
    option (google.cloud.operation_service) = "GlobalOperations";
  }
}
EOF
fi


# Patch compute v1 compute.proto to include InstanceSettings and InstanceSettingsService (which exists in apiv1/computepb) if missing
if ! grep -q "message InstanceSettings " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

message InstanceSettingsMetadata {
  // A metadata key/value items map.
  // The total size of all keys and values must be less than 512KB.
  map<string, string> items = 100526016;

  // Output only. [Output Only] Type of the resource. Always compute#metadata
  // for metadata.
  optional string kind = 3292052;
}

// Represents an Instance Settings resource. You can use instance settings to
// configure default settings for Compute Engine VM instances.
message InstanceSettings {
  // Specifies a fingerprint for instance settings, which is essentially a hash
  // of the instance settings resource's contents and used for optimistic
  // locking. The fingerprint is initially generated by Compute Engine and
  // changes after every request to modify or update the instance settings
  // resource. You must always provide an up-to-date fingerprint hash in order
  // to update or change the resource, otherwise the request will fail with
  // error 412 conditionNotMet.
  //
  // To see the latest fingerprint, make a get() request to
  // retrieve the resource.
  optional string fingerprint = 234678500;

  // Output only. [Output Only] Type of the resource. Alwayscompute#instance_settings for instance settings.
  optional string kind = 3292052;

  // The metadata key/value pairs assigned to all the instances in the
  // corresponding scope.
  optional InstanceSettingsMetadata metadata = 86866735;

  // Output only. [Output Only] URL of the zone where the resource resides
  // You must specify this field as part of the HTTP request URL. It is not
  // settable as a field in the request body.
  optional string zone = 3744684;
}

// A request message for InstanceSettingsService.Get. See the method description for details.
message GetInstanceSettingRequest {
  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the zone for this request.
  string zone = 3744684 [(google.api.field_behavior) = REQUIRED];
}

// A request message for InstanceSettingsService.Patch. See the method description for details.
message PatchInstanceSettingRequest {
  // The body resource for this request
  InstanceSettings instance_settings_resource = 290689920 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  optional string request_id = 37109963;

  // update_mask indicates fields to be updated as part of this request.
  optional string update_mask = 500079778;

  // The zone scoping this request. It should conform to RFC1035.
  string zone = 3744684 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "zone"
  ];
}

service InstanceSettingsService {
  option (google.api.default_host) =
    "compute.googleapis.com";

  option (google.api.oauth_scopes) =
    "https://www.googleapis.com/auth/compute,"
    "https://www.googleapis.com/auth/cloud-platform";

  // Get Instance settings.
  rpc Get(GetInstanceSettingRequest) returns (InstanceSettings) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/zones/{zone}/instanceSettings"
    };
    option (google.api.method_signature) = "project,zone";
  }

  // Patch Instance settings
  rpc Patch(PatchInstanceSettingRequest) returns (Operation) {
    option (google.api.http) = {
      body: "instance_settings_resource"
      patch: "/compute/v1/projects/{project}/zones/{zone}/instanceSettings"
    };
    option (google.api.method_signature) = "project,zone,instance_settings_resource";
    option (google.cloud.operation_service) = "ZoneOperations";
  }
}
EOF
fi

# Patch compute v1 compute.proto to include NamedSet and Routers NamedSet methods if missing
if ! grep -q "message NamedSet " google/cloud/compute/v1/compute.proto; then
cat >> google/cloud/compute/v1/compute.proto <<'EOF'

// A request message for Routers.DeleteNamedSet. See the method description for details.
message DeleteNamedSetRouterRequest {
  // The Named Set name for this request. Name must conform to RFC1035
  optional string named_set = 164134492;

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region for this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

  // Name of the Router resource where Named Set is defined.
  string router = 148608841 [(google.api.field_behavior) = REQUIRED];

}

// A request message for Routers.GetNamedSet. See the method description for details.
message GetNamedSetRouterRequest {
  // The Named Set name for this request. Name must conform to RFC1035
  optional string named_set = 164134492;

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the region for this request.
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];

  // Name of the Router resource to query for the named set. The name should
  // conform to RFC1035.
  string router = 148608841 [(google.api.field_behavior) = REQUIRED];

}

// A request message for Routers.ListNamedSets. See the method description for details.
message ListNamedSetsRoutersRequest {
  // A filter expression that filters resources listed in the response. Most
  // Compute resources support two types of filter expressions:
  // expressions that support regular expressions and expressions that follow
  // API improvement proposal AIP-160.
  // These two types of filter expressions cannot be mixed in one request.
  //
  // If you want to use AIP-160, your expression must specify the field name, an
  // operator, and the value that you want to use for filtering. The value
  // must be a string, a number, or a boolean. The operator
  // must be either `=`, `!=`, `>`, `<`, `<=`, `>=` or `:`.
  //
  // For example, if you are filtering Compute Engine instances, you can
  // exclude instances named `example-instance` by specifying
  // `name != example-instance`.
  //
  // The `:*` comparison can be used to test whether a key has been defined.
  // For example, to find all objects with `owner` label use:
  // ```
  // labels.owner:*
  // ```
  //
  // You can also filter nested fields. For example, you could specify
  // `scheduling.automaticRestart = false` to include instances only
  // if they are not scheduled for automatic restarts. You can use filtering
  // on nested fields to filter based onresource labels.
  //
  // To filter on multiple expressions, provide each separate expression within
  // parentheses. For example:
  // ```
  // (scheduling.automaticRestart = true)
  // (cpuPlatform = "Intel Skylake")
  // ```
  // By default, each expression is an `AND` expression. However, you
  // can include `AND` and `OR` expressions explicitly.
  // For example:
  // ```
  // (cpuPlatform = "Intel Skylake") OR
  // (cpuPlatform = "Intel Broadwell") AND
  // (scheduling.automaticRestart = true)
  // ```
  //
  // If you want to use a regular expression, use the `eq` (equal) or `ne`
  // (not equal) operator against a single un-parenthesized expression with or
  // without quotes or against multiple parenthesized expressions. Examples:
  //
  // `fieldname eq unquoted literal`
  // `fieldname eq 'single quoted literal'`
  // `fieldname eq "double quoted literal"`
  // `(fieldname1 eq literal) (fieldname2 ne "literal")`
  //
  // The literal value is interpreted as a regular expression using GoogleRE2 library syntax.
  // The literal value must match the entire field.
  //
  // For example, to filter for instances that do not end with name "instance",
  // you would use `name ne .*instance`.
  //
  // You cannot combine constraints on multiple fields using regular
  // expressions.
  optional string filter = 336120696;

  // The maximum number of results per page that should be returned.
  // If the number of available results is larger than `maxResults`,
  // Compute Engine returns a `nextPageToken` that can be used to get
  // the next page of results in subsequent list requests. Acceptable values are
  // `0` to `500`, inclusive. (Default: `500`)
  optional uint32 max_results = 54715419;

  // Sorts list results by a certain order. By default, results
  // are returned in alphanumerical order based on the resource name.
  //
  // You can also sort results in descending order based on the creation
  // timestamp using `orderBy="creationTimestamp desc"`. This sorts
  // results based on the `creationTimestamp` field in
  // reverse chronological order (newest result first). Use this to sort
  // resources like operations so that the newest operation is returned first.
  //
  // Currently, only sorting by `name` or
  // `creationTimestamp desc` is supported.
  optional string order_by = 160562920;

  // Specifies a page token to use. Set `pageToken` to the
  // `nextPageToken` returned by a previous list request to get
  // the next page of results.
  optional string page_token = 19994697;

  // Project ID for this request.
  string project = 227560217 [(google.api.field_behavior) = REQUIRED];

  // Name of the region for this request.
  string region = 138946292 [(google.api.field_behavior) = REQUIRED];

  // Name or id of the resource for this request.
  // Name should conform to RFC1035.
  string router = 148608841 [(google.api.field_behavior) = REQUIRED];

}

//
message NamedSet {
  // This named set's type
  enum Type {
    // A value indicating that the enum field is not set.
    UNDEFINED_TYPE = 0;

    // The Named Set is a Community Named Set.
    NAMED_SET_TYPE_COMMUNITY = 263444871;

    // The Named Set is a Prefix Named Set.
    NAMED_SET_TYPE_PREFIX = 228038036;

  }

  // An optional description of named set.
  optional string description = 422937596;

  // CEL expressions that are comparable to constructs of this set's type
  // (see Policy Language).
  repeated Expr elements = 528531703;

  // A fingerprint for the Named Set being applied to this Router, which is
  // essentially a hash of the Named Set used for optimistic locking.
  // The fingerprint is initially generated by Compute Engine and changes
  // after every request to modify or update the Named Set. You must always
  // provide an up-to-date fingerprint hash in order to update or change
  // labels.
  //
  // To see the latest fingerprint, make a getNamedSet() request
  // to retrieve a Named Set.
  optional string fingerprint = 234678500;

  // This set's name, which must be a resource ID segment and unique within all
  // named sets owned by the Router. Name should conform to RFC1035.
  optional string name = 3373707;

  // This named set's type
  // Check the Type enum for the list of possible values.
  optional string type = 3575610;

}

// A request message for Routers.PatchNamedSet. See the method description for details.
message PatchNamedSetRouterRequest {
  // The body resource for this request
  NamedSet named_set_resource = 408608401 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region for this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

  // Name of the Router resource where Named Set is defined.
  string router = 148608841 [(google.api.field_behavior) = REQUIRED];

}

//
message RoutersGetNamedSetResponse {
  // end_interface: MixerGetResponseWithEtagBuilder
  optional string etag = 3123477;

  optional NamedSet resource = 195806222;

}

//
message RoutersListNamedSets {
  optional string etag = 3123477;

  // [Output Only] The unique identifier for the resource. This identifier is
  // defined by the server.
  optional string id = 3355;

  // Output only. [Output Only] Type of resource. Alwayscompute#routersListNamedSets for lists of named sets.
  optional string kind = 3292052;

  // [Output Only] This token allows you to get the next page of results for
  // list requests. If the number of results is larger thanmaxResults, use the nextPageToken as a value for
  // the query parameter pageToken in the next list request.
  // Subsequent list requests will have their own nextPageToken to
  // continue paging through the results.
  optional string next_page_token = 79797525;

  // [Output Only] A list of named sets.
  repeated NamedSet result = 139315229;

  // Output only. [Output Only] Server-defined URL for this resource.
  optional string self_link = 456214797;

  // Output only. [Output Only] Unreachable resources.
  repeated string unreachables = 243372063;

  // [Output Only] Informational warning message.
  optional Warning warning = 50704284;

}

// A request message for Routers.UpdateNamedSet. See the method description for details.
message UpdateNamedSetRouterRequest {
  // The body resource for this request
  NamedSet named_set_resource = 408608401 [(google.api.field_behavior) = REQUIRED];

  // Project ID for this request.
  string project = 227560217 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "project"
  ];

  // Name of the region for this request.
  string region = 138946292 [
    (google.api.field_behavior) = REQUIRED,
    (google.cloud.operation_request_field) = "region"
  ];

  // An optional request ID to identify requests. Specify a unique request ID so
  // that if you must retry your request, the server will know to ignore the
  // request if it has already been completed.
  //
  // For example, consider a situation where you make an initial request and
  // the request times out. If you make the request again with the same
  // request ID, the server can check if original operation with the same
  // request ID was received, and if so, will ignore the second request. This
  // prevents clients from accidentally creating duplicate commitments.
  //
  // The request ID must be
  // a valid UUID with the exception that zero UUID is not supported
  // (00000000-0000-0000-0000-000000000000).
  optional string request_id = 37109963;

  // Name of the Router resource where Named Set is defined.
  string router = 148608841 [(google.api.field_behavior) = REQUIRED];

}
EOF
fi

if ! grep -q "rpc DeleteNamedSet" google/cloud/compute/v1/compute.proto; then
  python3 -c '
with open("google/cloud/compute/v1/compute.proto", "r") as f:
    content = f.read()

target = "  rpc UpdateRoutePolicy(UpdateRoutePolicyRouterRequest) returns (Operation) {"
idx = content.find(target)
if idx != -1:
    end_of_method = content.find("  }\n\n}", idx)
    if end_of_method != -1:
        insert_pos = end_of_method + 4
        rpcs = """
  // Deletes Named Set
  rpc DeleteNamedSet(DeleteNamedSetRouterRequest) returns (Operation) {
    option (google.api.http) = {
      post: "/compute/v1/projects/{project}/regions/{region}/routers/{router}/deleteNamedSet"
    };
    option (google.api.method_signature) = "project,region,router";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc GetNamedSet(GetNamedSetRouterRequest) returns (RoutersGetNamedSetResponse) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/routers/{router}/getNamedSet"
    };
    option (google.api.method_signature) = "project,region,router";
  }

  rpc ListNamedSets(ListNamedSetsRoutersRequest) returns (RoutersListNamedSets) {
    option (google.api.http) = {
      get: "/compute/v1/projects/{project}/regions/{region}/routers/{router}/listNamedSets"
    };
    option (google.api.method_signature) = "project,region,router";
  }

  rpc PatchNamedSet(PatchNamedSetRouterRequest) returns (Operation) {
    option (google.api.http) = {
      body: "named_set_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/routers/{router}/patchNamedSet"
    };
    option (google.api.method_signature) = "project,region,router,named_set_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }

  rpc UpdateNamedSet(UpdateNamedSetRouterRequest) returns (Operation) {
    option (google.api.http) = {
      body: "named_set_resource"
      post: "/compute/v1/projects/{project}/regions/{region}/routers/{router}/updateNamedSet"
    };
    option (google.api.method_signature) = "project,region,router,named_set_resource";
    option (google.cloud.operation_service) = "RegionOperations";
  }
"""
        new_content = content[:insert_pos] + rpcs + content[insert_pos:]
        with open("google/cloud/compute/v1/compute.proto", "w") as f:
            f.write(new_content)
'
fi

if (which protoc); then
    echo "Found protoc version $(protoc --version)"
else
    echo "Installing protoc"
    if [ "$(uname)" == "Darwin" ]; then
      brew install protobuf
    else
      echo "apt update..."
      sudo apt update
      echo "apt install..."
      sudo apt install -y protobuf-compiler
    fi
fi

# Enable nullglob shell option so that unmatched glob patterns (e.g. if certain subdirectories don't contain any .proto files)
# expand to an empty string instead of the literal wildcard string, avoiding protoc errors.
shopt -s nullglob
PROTO_FILES=(
    ${REPO_ROOT}/mockgcp/apis/google/apps/cloudidentity/*/*.proto
    ${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/apigee/*/*.proto
    ${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/networkconnectivity/*/*.proto
    ${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/servicenetworking/*/*.proto
    ${REPO_ROOT}/mockgcp/apis/google/cloud/binaryauthorization/*/*.proto
    ${VERSION_DIR}/google/*/*.proto
    ${VERSION_DIR}/google/analytics/*/*/*.proto
    ${VERSION_DIR}/google/privacy/dlp/v2/*.proto
    ${VERSION_DIR}/google/api/*.proto
    ${VERSION_DIR}/google/api/*/*/*.proto
    ${VERSION_DIR}/google/appengine/*/*.proto
    ${VERSION_DIR}/google/bigtable/*/*/*.proto
    ${VERSION_DIR}/google/cloud/bigquery/*/*.proto
    ${VERSION_DIR}/google/cloud/*/*/*.proto
    ${VERSION_DIR}/google/cloud/*/*/*/*.proto
    ${VERSION_DIR}/google/cloud/*/*/*/*/*.proto
    ${VERSION_DIR}/google/dataflow/*/*.proto
    ${VERSION_DIR}/google/firestore/*/*.proto
    ${VERSION_DIR}/google/firestore/*/*/*.proto
    ${VERSION_DIR}/google/iam/v1/*.proto
    ${VERSION_DIR}/google/iam/admin/v1/*.proto
    ${VERSION_DIR}/google/logging/v2/*.proto
    ${VERSION_DIR}/google/monitoring/v3/*.proto
    ${VERSION_DIR}/google/monitoring/metricsscope/v1/*.proto
    ${VERSION_DIR}/google/monitoring/dashboard/v1/*.proto
    ${VERSION_DIR}/google/devtools/cloudbuild/*/*.proto
    ${VERSION_DIR}/google/devtools/artifactregistry/*/*.proto
    ${VERSION_DIR}/google/devtools/testing/*/*.proto
    ${VERSION_DIR}/google/spanner/admin/instance/v1/*.proto
    ${VERSION_DIR}/google/spanner/admin/database/v1/*.proto
    ${VERSION_DIR}/google/storage/control/v2/*.proto
    ${VERSION_DIR}/google/storage/v1/*.proto
    ${VERSION_DIR}/google/pubsub/v1/*.proto
    ${VERSION_DIR}/google/maps/mapmanagement/*/*.proto
    ${VERSION_DIR}/google/cloud/memorystore/v1/*.proto
    ${VERSION_DIR}/google/container/*/*.proto
    ${VERSION_DIR}/google/privacy/dlp/v2/*.proto
    ${VERSION_DIR}/grafeas/v1/*.proto
    ${VERSION_DIR}/google/iam/v3/*.proto
    ${VERSION_DIR}/google/identity/*/*/*.proto
)
# Disable nullglob shell option to restore the default shell globbing behavior
shopt -u nullglob

# Compile the protocols to a single descriptor set binary file (.pb).
# 2> >(...) redirects stderr into process substitution to filter out noisy "Import ... is unused" warnings.
VERSIONED_TMP="${VERSIONED_OUTPUT_PATH}.tmp.$$"
protoc --include_imports --include_source_info \
    --experimental_allow_proto3_optional \
    -I ${VERSION_DIR}/ \
    -I ${REPO_ROOT}/mockgcp/apis \
    "${PROTO_FILES[@]}" \
    -o "${VERSIONED_TMP}" 2> >(grep -v "Import .* is unused" >&2)
mv -f "${VERSIONED_TMP}" "${VERSIONED_OUTPUT_PATH}"

sync_output_path
printf '%s\n' "${SCRIPT_HASH}" > "${VERSIONED_OUTPUT_PATH}.hash.tmp.$$"
mv -f "${VERSIONED_OUTPUT_PATH}.hash.tmp.$$" "${VERSIONED_OUTPUT_PATH}.hash"

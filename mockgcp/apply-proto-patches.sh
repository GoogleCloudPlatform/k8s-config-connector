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

set -x

REPO_ROOT=$(git rev-parse --show-toplevel)
cd ${REPO_ROOT}/mockgcp

cd tools/patch-proto

go run . --file ${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/apigee/v1/service.proto --service "ProjectsServer" --mode "replace" <<EOF
  // Provisions a new Apigee organization with a functioning runtime. This is the standard way to create trial organizations for a free Apigee trial.
  rpc ProvisionOrganizationProject(ProvisionOrganizationProjectRequest) returns (.google.longrunning.Operation) {
    option (google.api.http) = {
      post: "/v1/{name=projects/*}:provisionOrganization"
      body: "project"
    };
  };
EOF

sed -i 's/{project=projects\/\*}:addFirebase/{name=projects\/\*}:addFirebase/' ${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/firebase/v1beta1/service.proto

# Spanner patches

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/spanner/admin/instance/v1/spanner_instance_admin.proto --message AutoscalingTargets --mode append <<EOF

  // Optional. The target total cpu utilization percentage that the autoscaler
  // should be trying to achieve for the instance. This number is on a scale
  // from 0 (no utilization) to 100 (full utilization). The valid range is
  // [10, 90] inclusive.
  int32 total_cpu_utilization_percent = 4;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/spanner/admin/instance/v1/spanner_instance_admin.proto --message AutoscalingConfigOverrides --mode append <<EOF

  // Optional. If specified, overrides the
  // autoscaling target \`total_cpu_utilization_percent\`
  // in the top-level autoscaling configuration for the selected replicas.
  int32 autoscaling_target_total_cpu_utilization_percent = 4;

  // Optional. If true, disables high priority CPU autoscaling for the
  // selected replicas and ignores
  // [high_priority_cpu_utilization_percent][google.spanner.admin.instance.v1.AutoscalingConfig.AutoscalingTargets.high_priority_cpu_utilization_percent]
  // in the top-level autoscaling configuration.
  bool disable_high_priority_cpu_autoscaling = 5;

  // Optional. If true, disables total CPU autoscaling for the selected
  // replicas and ignores
  // [total_cpu_utilization_percent][google.spanner.admin.instance.v1.AutoscalingConfig.AutoscalingTargets.total_cpu_utilization_percent]
  // in the top-level autoscaling configuration.
  bool disable_total_cpu_autoscaling = 6;

EOF

# SQL patches

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message BackupConfiguration --mode append <<EOF

  // The tier of the backup.

  optional string backup_tier = 14;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message IpConfiguration --mode append <<EOF

  // The server certificate rotation mode.

  optional string server_certificate_rotation_mode = 10;

  // The server CA mode.
  optional string server_ca_mode = 11;

  // The server CA pool.
  optional string server_ca_pool = 12;

  // Custom Subject Alternative Names.
  repeated string custom_subject_alternative_names = 13;

EOF

cat >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto <<EOF

// Config used to determine the final backup settings for the instance.
message FinalBackupConfig {
  // Whether the final backup is enabled for the instance.
  google.protobuf.BoolValue enabled = 1;

  // The number of days to retain the final backup after the instance deletion.
  google.protobuf.Int32Value retention_days = 2;
}

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message InsightsConfig --mode append <<EOF

  // Optional. Whether enhanced query insights feature is enabled.
  google.protobuf.BoolValue enhanced_query_insights_enabled = 10;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message PscConfig --mode append <<EOF

  // Optional. The network attachment of the consumer network that the
  // Private Service Connect enabled Cloud SQL instance is
  // authorized to connect via PSC interface.
  // format: projects/PROJECT/regions/REGION/networkAttachments/ID
  optional string network_attachment_uri = 4;

  // Optional. Indicates whether Private Service Connect DNS automation is
  // enabled for this instance.
  optional bool psc_auto_dns_enabled = 5;

  // Optional. Indicates whether Private Service Connect write endpoint DNS
  // automation is enabled for this instance.
  optional bool psc_write_endpoint_dns_enabled = 6;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message Settings --mode append <<EOF

  // Maximum replication lag in seconds.

  optional int32 replication_lag_max_seconds = 100;

  // Config used to determine the final backup settings for the instance.
  FinalBackupConfig final_backup_config = 101;

  // When this parameter is set to true, Cloud SQL retains backups of the instance even after the instance is deleted.
  google.protobuf.BoolValue retain_backups_on_delete = 102;

  // Optional. Provisioned number of I/O operations per second for the data disk.

  optional int64 data_disk_provisioned_iops = 43;

  // Optional. Provisioned throughput measured in MiB per second for the data disk.

  optional int64 data_disk_provisioned_throughput = 44;

  // Optional. The managed connection pooling configuration for the instance.
  optional ConnectionPoolConfig connection_pool_config = 45;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --enum SqlDataDiskType --mode append <<EOF

  // A hyperdisk balanced data disk.
  HYPERDISK_BALANCED = 4;

EOF

cat >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto <<EOF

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

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message DatabaseInstance --mode append <<EOF

  // Whether to include replicas for major version upgrade.

  optional bool include_replicas_for_major_version_upgrade = 56;



  // Whether the instance satisfies PZI.

  optional bool satisfies_pzi = 57;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_users.proto --message User --mode append <<EOF

  // The status of the user's IAM authentication.

  optional string iam_status = 14;

  // Optional. Role memberships of the user
  repeated string database_roles = 15;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/sql/v1beta4/cloud_sql_users.proto --message SqlUsersUpdateRequest --mode append <<EOF

  // Optional. List of database roles to grant to the user.
  repeated string database_roles = 5;

  // Optional. Specifies whether to revoke existing roles.
  optional bool revoke_existing_roles = 6;

EOF



# AlloyDB patches

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/alloydb/v1beta/resources.proto --message ConnectionPoolConfig --mode append <<EOF

  // The number of pooler instances.

  int32 pooler_count = 14;

EOF

# Container/GKE patches

sed -i '/message NodeNetworkConfig {/,/}/ s/string subnetwork = 19 \[(google.api.field_behavior) = OUTPUT_ONLY\];/string subnetwork = 19;/' ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message AdditionalIPRangesConfig --mode append <<EOF

  // Output only. The status of the additional pod ranges.
  string status = 3;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message DNSEndpointConfig --mode append <<EOF

  // Controls whether the k8s token auth is allowed via DNS.

  optional bool enable_k8s_tokens_via_dns = 5;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message LinuxNodeConfig --mode append <<'EOF'


  // Configuration for swap memory on a node pool.
  message SwapConfig {
    // Defines encryption settings for the swap space.
    message EncryptionConfig {
      // Optional. If true, swap space will not be encrypted.
      // Defaults to false (encrypted).
      optional bool disabled = 1;
    }

    // Swap on the node's boot disk.
    message BootDiskProfile {
      // Optional. Specifies the size of the swap space. If omitted, GKE
      // determines an optimal size based on node memory.
      oneof swap_size {
        // Specifies the size of the swap space in gibibytes (GiB).
        int64 swap_size_gib = 1;

        // Specifies the size of the swap space as a percentage of the boot disk
        // size.
        int32 swap_size_percent = 2;
      }
    }

    // Swap on the local SSD shared with pod ephemeral storage.
    message EphemeralLocalSsdProfile {
      // Specifies the size of the swap space to be provisioned.
      oneof swap_size {
        // Specifies the size of the swap space in gibibytes (GiB).
        int64 swap_size_gib = 1;

        // Specifies the size of the swap space as a percentage of the ephemeral
        // local SSD capacity.
        int32 swap_size_percent = 2;
      }
    }

    // Provisions a new, separate local NVMe SSD exclusively for swap.
    message DedicatedLocalSsdProfile {
      // The number of physical local NVMe SSD disks to attach.
      int64 disk_count = 1;
    }

    // Optional. Enables or disables swap for the node pool.
    optional bool enabled = 1;

    // Optional. If omitted, swap space is encrypted by default.
    optional EncryptionConfig encryption_config = 2;

    // Optional. Defines the backing storage for the swap space.
    // If omitted, defaults to the 'boot_disk_profile'.
    oneof performance_profile {
      // Swap on the node's boot disk.
      BootDiskProfile boot_disk_profile = 3;

      // Swap on the local SSD shared with pod ephemeral storage.
      EphemeralLocalSsdProfile ephemeral_local_ssd_profile = 4;

      // Provisions a new, separate local NVMe SSD exclusively for swap.
      DedicatedLocalSsdProfile dedicated_local_ssd_profile = 5;
    }
  }

  // Optional. Enables and configures swap space on nodes.
  // If omitted, swap is disabled.
  optional SwapConfig swap_config = 12;

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message DatabaseEncryption --mode replace <<'EOF'
  // State of etcd encryption.
  enum State {
    // Should never be set
    UNKNOWN = 0;

    // Secrets in etcd are encrypted.
    ENCRYPTED = 1;

    // Secrets in etcd are stored in plain text (at etcd level) - this is
    // unrelated to Compute Engine level full disk encryption.
    DECRYPTED = 2;

    // Secrets in etcd are encrypted.
    ALL_OBJECTS_ENCRYPTION_ENABLED = 3;
  }

  // Current State of etcd encryption.
  enum CurrentState {
    // Should never be set
    CURRENT_STATE_UNSPECIFIED = 0;

    // Secrets in etcd are encrypted.
    CURRENT_STATE_ENCRYPTED = 7;

    // Secrets in etcd are stored in plain text (at etcd level) - this is
    // unrelated to Compute Engine level full disk encryption.
    CURRENT_STATE_DECRYPTED = 2;

    // Encryption (or re-encryption with a different CloudKMS key)
    // of Secrets is in progress.
    CURRENT_STATE_ENCRYPTION_PENDING = 3;

    // Encryption (or re-encryption with a different CloudKMS key) of Secrets in
    // etcd encountered an error.
    CURRENT_STATE_ENCRYPTION_ERROR = 4;

    // De-crypting Secrets to plain text in etcd is in progress.
    CURRENT_STATE_DECRYPTION_PENDING = 5;

    // De-crypting Secrets to plain text in etcd encountered an error.
    CURRENT_STATE_DECRYPTION_ERROR = 6;
  }

  // OperationError records errors seen from CloudKMS keys
  // encountered during updates to DatabaseEncryption configuration.
  message OperationError {
    // CloudKMS key resource that had the error.
    string key_name = 1;

    // Description of the error seen during the operation.
    string error_message = 2;

    // Time when the CloudKMS error was seen.
    google.protobuf.Timestamp timestamp = 3;
  }

  // Name of CloudKMS key to use for the encryption of secrets in etcd.
  // Ex. projects/my-project/locations/global/keyRings/my-ring/cryptoKeys/my-key
  string key_name = 1;

  // The desired state of etcd encryption.
  State state = 2;

  // Output only. The current state of etcd encryption.
  optional CurrentState current_state = 3
      [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. Keys in use by the cluster for decrypting
  // existing objects, in addition to the key in `key_name`.
  //
  // Each item is a CloudKMS key resource.
  repeated string decryption_keys = 4
      [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. Records errors seen during DatabaseEncryption update
  // operations.
  repeated OperationError last_operation_errors = 5
      [(google.api.field_behavior) = OUTPUT_ONLY];
EOF

# Append PrivilegedAdmissionConfig message and update Autopilot & ClusterUpdate
cat <<EOF >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto

// PrivilegedAdmissionConfig stores the list of authorized allowlist paths for the cluster.
message PrivilegedAdmissionConfig {
  // The customer allowlist Cloud Storage paths for the cluster.
  repeated string allowlist_paths = 1;
}
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --enum WorkloadVulnerabilityMode --mode append <<EOF

    // Applies enterprise vulnerability scanning settings for cluster workloads.
    ENTERPRISE = 3;
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message Autopilot --mode append <<EOF

  // PrivilegedAdmissionConfig is the configuration related to privileged admission control.
  PrivilegedAdmissionConfig privileged_admission_config = 4;
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message ClusterUpdate --mode append <<EOF

  // DesiredPrivilegedAdmissionConfig is the desired privileged admission control.
  optional PrivilegedAdmissionConfig desired_privileged_admission_config = 157;
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message ContainerdConfig --mode append <<'EOF'

  // Defines writable cgroups configuration.
  message WritableCgroups {
    // Optional. Whether writable cgroups is enabled.
    bool enabled = 1 [(google.api.field_behavior) = OPTIONAL];
  }

  // RegistryHostConfig configures the top-level structure for a single
  // containerd registry server's configuration, which represents one hosts.toml
  // file on the node. It will override the same fqdns in
  // PrivateRegistryAccessConfig.
  message RegistryHostConfig {
    // CertificateConfig configures certificate for the registry.
    message CertificateConfig {
      // One of the methods to configure the certificate.
      oneof certificate {
        // The URI configures a secret from
        // [Secret Manager](https://cloud.google.com/secret-manager)
        // in the format
        // "projects/$PROJECT_ID/secrets/$SECRET_NAME/versions/$VERSION" for
        // global secret or
        // "projects/$PROJECT_ID/locations/$REGION/secrets/$SECRET_NAME/versions/$VERSION"
        // for regional secret. Version can be fixed (e.g. "2") or "latest"
        string gcp_secret_manager_secret_uri = 1;
      }
    }

    // CertificateConfigPair configures pairs of certificates, which is used for
    // client certificate and key pairs under a registry.
    message CertificateConfigPair {
      // Cert configures the client certificate.
      CertificateConfig cert = 1;

      // Key configures the client private key. Optional.
      CertificateConfig key = 2;
    }

    // RegistryHeader configures headers for the registry.
    message RegistryHeader {
      // Key configures the header key.
      string key = 1;

      // Value configures the header value.
      repeated string value = 2;
    }

    // HostCapability configures capabilities for the registry host.
    enum HostCapability {
      // UNKNOWN should never be set.
      HOST_CAPABILITY_UNSPECIFIED = 0;

      // Pull represents the capability to fetch manifests and blobs by digest.
      HOST_CAPABILITY_PULL = 1;

      // Resolve represents the capability to fetch manifests by name.
      HOST_CAPABILITY_RESOLVE = 2;

      // Push represents the capability to push blobs and manifests.
      HOST_CAPABILITY_PUSH = 3;
    }

    // HostConfig configures the registry host under a given Server.
    message HostConfig {
      // Host configures the registry host/mirror.
      // It supports fully qualified domain names (FQDNs) and IP addresses.
      // Specifying scheme, port or path is supported. Scheme can only be http
      // or https.
      // Wildcards are NOT supported.
      // Examples:
      // - `my.customdomain.com`
      // - `https://my.customdomain.com/path`
      // - `10.0.1.2:5000`
      string host = 1;

      // Capabilities represent the capabilities of the registry host,
      // specifying what operations a host is capable of performing.
      // If not set, containerd enables all capabilities by default.
      repeated HostCapability capabilities = 2;

      // OverridePath is used to indicate the host's API root endpoint is
      // defined in the URL path rather than by the API specification. This may
      // be used with non-compliant OCI registries which are missing the /v2
      // prefix.
      // If not set, containerd sets default false.
      bool override_path = 3;

      // Header configures the registry host headers.
      repeated RegistryHeader header = 4;

      // CA configures the registry host certificate.
      repeated CertificateConfig ca = 5;

      // Client configures the registry host client certificate and key.
      repeated CertificateConfigPair client = 6;

      // Specifies the maximum duration allowed for a connection attempt to
      // complete. A shorter timeout helps reduce delays when falling back to
      // the original registry if the mirror is unreachable.
      // Maximum allowed value is 180s. If not set, containerd sets default 30s.
      // The value should be a decimal number of seconds with an `s` suffix.
      google.protobuf.Duration dial_timeout = 7;
    }

    // Defines the host name of the registry server, which will be used to
    // create configuration file as /etc/containerd/hosts.d/<server>/hosts.toml.
    // It supports fully qualified domain names (FQDN) and IP addresses:
    // Specifying port is supported, while scheme and path are NOT supported.
    // Wildcards are NOT supported.
    // Examples:
    // - `my.customdomain.com`
    // - `10.0.1.2:5000`
    string server = 1;

    // HostConfig configures a list of host-specific configurations for the
    // server.
    // Each server can have at most 10 host configurations.
    repeated HostConfig hosts = 2;
  }

  // Optional. WritableCgroups defines writable cgroups configuration for the
  // node pool.
  WritableCgroups writable_cgroups = 2 [(google.api.field_behavior) = OPTIONAL];

  // RegistryHostConfig configures containerd registry host configuration.
  // Each registry_hosts represents a hosts.toml file.
  // At most 25 registry_hosts are allowed.
  repeated RegistryHostConfig registry_hosts = 3;
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message MaintenanceExclusionOptions --mode append <<'EOF'

  // EndTimeBehavior specifies the behavior of the exclusion end time.
  enum EndTimeBehavior {
    // END_TIME_BEHAVIOR_UNSPECIFIED is the default behavior, which is fixed
    // end time.
    END_TIME_BEHAVIOR_UNSPECIFIED = 0;

    // UNTIL_END_OF_SUPPORT means the exclusion will be in effect until the
    // end of the support of the cluster's current version.
    UNTIL_END_OF_SUPPORT = 1;
  }

  EndTimeBehavior end_time_behavior = 2;
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message NodePool --mode append <<'EOF'

  // Defines the maintenance exclusion for the node pool.
  message ExclusionUntilEndOfSupport {
    // Optional. Indicates whether the exclusion is enabled.
    bool enabled = 1 [(google.api.field_behavior) = OPTIONAL];

    // Output only. The start time of the maintenance exclusion. It is output
    // only. It is the exclusion creation time.
    google.protobuf.Timestamp start_time = 2
        [(google.api.field_behavior) = OUTPUT_ONLY];

    // Output only. The end time of the maintenance exclusion. It is output
    // only. It is the cluster control plane version's end of support time, or
    // end of extended support time when the cluster is on extended support
    // channel.
    google.protobuf.Timestamp end_time = 3
        [(google.api.field_behavior) = OUTPUT_ONLY];
  }

  // Defines the maintenance policy for the node pool.
  message NodePoolMaintenancePolicy {
    // Optional. The exclusion until end of support for the node pool.
    ExclusionUntilEndOfSupport exclusion_until_end_of_support = 1
        [(google.api.field_behavior) = OPTIONAL];
  }

  // Optional. Specifies the maintenance policy for the node pool.
  NodePoolMaintenancePolicy maintenance_policy = 118
      [(google.api.field_behavior) = OPTIONAL];
EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/container/v1beta1/cluster_service.proto --message UpdateNodePoolRequest --mode append <<'EOF'

  // Optional. Specifies the maintenance policy for the node pool, including
  // maintenance exclusion options.
  NodePool.NodePoolMaintenancePolicy maintenance_policy = 52
      [(google.api.field_behavior) = OPTIONAL];
EOF




# ResourceManager v1 patches - temporarily switching to proto3 because patch-proto has issues with proto2
API_PROTO=${REPO_ROOT}/mockgcp/apis/mockgcp/cloud/resourcemanager/v1/api.proto

if ! grep -q "FoldersServer" "${API_PROTO}" || ! grep -q "TestIamPermissions" "${API_PROTO}"; then
  sed -i 's/^syntax = "proto2";/syntax = "proto3";/' ${API_PROTO}

  go run . --file ${API_PROTO} --message "TestIamPermissionsRequest" --mode "replace" <<EOF
  // REQUIRED: The resource for which the permission checking is to be performed.
  optional string resource = 1;

  // The set of permissions to check for the resource.
  repeated string permissions = 2 [json_name="permissions"];
EOF

  go run . --file ${API_PROTO} --service "FoldersServer" --mode "append" <<EOF
  // Returns permissions that a caller has on the specified project.
  rpc TestIamPermissions(TestIamPermissionsRequest) returns (TestIamPermissionsResponse) {
    option (google.api.http) = {
      post: "/v1/{resource=folders/*}:testIamPermissions"
      body: "*"
    };
  };
EOF

  go run . --file ${API_PROTO} --service "OrganizationsServer" --mode "append" <<EOF
  // Returns permissions that a caller has on the specified project.
  rpc TestIamPermissions(TestIamPermissionsRequest) returns (TestIamPermissionsResponse) {
    option (google.api.http) = {
      post: "/v1/{resource=organizations/*}:testIamPermissions"
      body: "*"
    };
  };
EOF

  go run . --file ${API_PROTO} --service "ProjectsServer" --mode "append" <<EOF
  // Returns permissions that a caller has on the specified project.
  rpc TestIamPermissions(TestIamPermissionsRequest) returns (TestIamPermissionsResponse) {
    option (google.api.http) = {
      post: "/v1/{resource=projects/*}:testIamPermissions"
      body: "*"
    };
  };
EOF

  sed -i 's/^syntax = "proto3";/syntax = "proto2";/' ${API_PROTO}
fi

# Dataform patches

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1beta1/dataform.proto --service "Dataform" --mode "append" <<EOF
  // Fetches a single Folder.
  rpc GetFolder(GetFolderRequest) returns (Folder) {
    option (google.api.http) = {
      get: "/v1beta1/{name=projects/*/locations/*/folders/*}"
    };
    option (google.api.method_signature) = "name";
  }

  // Creates a new Folder in a given project and location.
  rpc CreateFolder(CreateFolderRequest) returns (Folder) {
    option (google.api.http) = {
      post: "/v1beta1/{parent=projects/*/locations/*}/folders"
      body: "folder"
    };
    option (google.api.method_signature) = "parent,folder,folder_id";
  }

  // Updates a single Folder.
  rpc UpdateFolder(UpdateFolderRequest) returns (Folder) {
    option (google.api.http) = {
      patch: "/v1beta1/{folder.name=projects/*/locations/*/folders/*}"
      body: "folder"
    };
    option (google.api.method_signature) = "folder,update_mask";
  }

  // Deletes a single Folder.
  rpc DeleteFolder(DeleteFolderRequest)
      returns (google.protobuf.Empty) {
    option (google.api.http) = {
      delete: "/v1beta1/{name=projects/*/locations/*/folders/*}"
    };
    option (google.api.method_signature) = "name";
  }
EOF

cat >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1beta1/dataform.proto <<EOF

// \`GetFolder\` request message.
message GetFolderRequest {
  // Required. The folder's name.
  string name = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "dataform.googleapis.com/Folder"
    }
  ];
}

// \`CreateFolderRequest\` request message.
message CreateFolderRequest {
  // Required. The location in which to create the Folder. Must be in the
  // format \`projects/*/locations/*\`.
  string parent = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "locations.googleapis.com/Location"
    }
  ];

  // Required. The Folder to create.
  Folder folder = 2 [(google.api.field_behavior) = REQUIRED];

  // The ID to use for the Folder, which will become the final component of
  // the Folder's resource name.
  string folder_id = 3;
}

// \`UpdateFolder\` request message.
message UpdateFolderRequest {
  // Optional. Specifies the fields to be updated in the Folder. If left unset,
  // all fields will be updated.
  google.protobuf.FieldMask update_mask = 1
      [(google.api.field_behavior) = OPTIONAL];

  // Required. The updated Folder.
  Folder folder = 2 [(google.api.field_behavior) = REQUIRED];
}

// \`DeleteFolder\` request message.
message DeleteFolderRequest {
  // Required. The folder's name.
  string name = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "dataform.googleapis.com/Folder"
    }
  ];
}

// Represents a Dataform folder.
message Folder {
  option (google.api.resource) = {
    type: "dataform.googleapis.com/Folder"
    pattern: "projects/{project}/locations/{location}/folders/{folder}"
  };

  // Identifier. The Folder's name.
  string name = 1 [(google.api.field_behavior) = IDENTIFIER];

  // Required. The Folder's user-friendly name.
  string display_name = 2 [(google.api.field_behavior) = REQUIRED];

  // Optional. The containing Folder resource name.
  optional string containing_folder = 3 [(google.api.field_behavior) = OPTIONAL];

  // Output only. The resource name of the TeamFolder that this Folder is
  // associated with.
  optional string team_folder_name = 4 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. The timestamp of when the Folder was created.
  google.protobuf.Timestamp create_time = 5 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. The timestamp of when the Folder was last updated.
  google.protobuf.Timestamp update_time = 6 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. All the metadata information that is used internally to serve the resource.
  optional string internal_metadata = 7 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. The IAM principal identifier of the creator of the Folder.
  optional string creator_iam_principal = 8 [(google.api.field_behavior) = OUTPUT_ONLY];
}
EOF

# Overwrite dataform v1 protos with the updated version that has Workspace.disable_moves and TeamFolder
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/dataform/v1/* ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1/

# Overwrite tasks v2 protos with the updated version that has CmekConfig
cp ${REPO_ROOT}/mockgcp/apis/google/cloud/tasks/v2/* ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/tasks/v2/

if ! grep -q "rpc GetTeamFolder" ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1/dataform.proto; then
go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1/dataform.proto --service "Dataform" --mode "append" <<EOF
  // Fetches a single TeamFolder.
  rpc GetTeamFolder(GetTeamFolderRequest) returns (TeamFolder) {
    option (google.api.http) = {
      get: "/v1/{name=projects/*/locations/*/teamFolders/*}"
    };
    option (google.api.method_signature) = "name";
  }

  // Creates a new TeamFolder in a given project and location.
  rpc CreateTeamFolder(CreateTeamFolderRequest) returns (TeamFolder) {
    option (google.api.http) = {
      post: "/v1/{parent=projects/*/locations/*}/teamFolders"
      body: "team_folder"
    };
    option (google.api.method_signature) = "parent,team_folder";
  }

  // Updates a single TeamFolder.
  rpc UpdateTeamFolder(UpdateTeamFolderRequest) returns (TeamFolder) {
    option (google.api.http) = {
      patch: "/v1/{team_folder.name=projects/*/locations/*/teamFolders/*}"
      body: "team_folder"
    };
    option (google.api.method_signature) = "team_folder,update_mask";
  }

  // Deletes a single TeamFolder.
  rpc DeleteTeamFolder(DeleteTeamFolderRequest)
      returns (google.protobuf.Empty) {
    option (google.api.http) = {
      delete: "/v1/{name=projects/*/locations/*/teamFolders/*}"
    };
    option (google.api.method_signature) = "name";
  }
EOF

cat >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/dataform/v1/dataform.proto <<EOF

// \`GetTeamFolder\` request message.
message GetTeamFolderRequest {
  // Required. The team folder's name.
  string name = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "dataform.googleapis.com/TeamFolder"
    }
  ];
}

// \`CreateTeamFolder\` request message.
message CreateTeamFolderRequest {
  // Required. The location in which to create the TeamFolder. Must be in the
  // format \`projects/*/locations/*\`.
  string parent = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "locations.googleapis.com/Location"
    }
  ];

  // Required. The TeamFolder to create.
  TeamFolder team_folder = 2 [(google.api.field_behavior) = REQUIRED];
}

// \`UpdateTeamFolder\` request message.
message UpdateTeamFolderRequest {
  // Optional. Specifies the fields to be updated in the Folder. If left unset,
  // all fields will be updated.
  google.protobuf.FieldMask update_mask = 1
      [(google.api.field_behavior) = OPTIONAL];

  // Required. The updated TeamFolder.
  TeamFolder team_folder = 2 [(google.api.field_behavior) = REQUIRED];
}

// \`DeleteTeamFolder\` request message.
message DeleteTeamFolderRequest {
  // Required. The team folder's name.
  string name = 1 [
    (google.api.field_behavior) = REQUIRED,
    (google.api.resource_reference) = {
      type: "dataform.googleapis.com/TeamFolder"
    }
  ];
}

// Represents a Dataform team folder.
message TeamFolder {
  option (google.api.resource) = {
    type: "dataform.googleapis.com/TeamFolder"
    pattern: "projects/{project}/locations/{location}/teamFolders/{team_folder}"
  };

  // Identifier. The TeamFolder's name.
  string name = 1 [(google.api.field_behavior) = IDENTIFIER];

  // Required. The TeamFolder's user-friendly name.
  string display_name = 2 [(google.api.field_behavior) = REQUIRED];

  // Output only. The timestamp of when the TeamFolder was created.
  google.protobuf.Timestamp create_time = 3 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. The timestamp of when the TeamFolder was last updated.
  google.protobuf.Timestamp update_time = 4 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. Real-time metadata about the TeamFolder.
  string internal_metadata = 5 [(google.api.field_behavior) = OUTPUT_ONLY];

  // Output only. The IAM principal of the creator of the TeamFolder.
  string creator_iam_principal = 6 [(google.api.field_behavior) = OUTPUT_ONLY];
}
EOF
fi

# Composer patches

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/orchestration/airflow/service/v1/environments.proto --message SoftwareConfig --mode append <<EOF

  // Audit logs replication mode of the Cloud Composer environment.
  enum AuditLogsReplicationMode {
    // Default mode.
    AUDIT_LOGS_REPLICATION_MODE_UNSPECIFIED = 0;

    // Audit logs replication is disabled.
    AUDIT_LOGS_REPLICATION_DISABLED = 1;

    // Audit logs replication is enabled.
    AUDIT_LOGS_REPLICATION_ENABLED = 2;
  }

  // Optional. Whether or not audit logs are replicated to Cloud Logging.
  AuditLogsReplicationMode audit_logs_replication_mode = 11 [(google.api.field_behavior) = OPTIONAL];

EOF

go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/orchestration/airflow/service/v1/environments.proto --message PrivateEnvironmentConfig --mode append <<EOF

  // Represents the networking type of the environment.
  enum NetworkingType {
    // Default mode.
    NETWORKING_TYPE_UNSPECIFIED = 0;

    // Private Service Connect.
    PRIVATE_SERVICE_CONNECT = 1;

    // Public IP.
    PUBLIC = 2;
  }

  // Optional. The networking type of the environment.
  NetworkingType networking_type = 12 [(google.api.field_behavior) = OPTIONAL];

EOF

# Cloud Monitoring Dashboard patches
sed -i '/string prometheus_query = 6;/a \ \ \ \ // A query used to fetch time series with SQL.\n    OpsAnalyticsQuery ops_analytics_query = 8;' ${REPO_ROOT}/mockgcp/third_party/googleapis/google/monitoring/dashboard/v1/metrics.proto
cat >> ${REPO_ROOT}/mockgcp/third_party/googleapis/google/monitoring/dashboard/v1/metrics.proto <<EOF

// A query that produces an aggregated response and supporting data.
message OpsAnalyticsQuery {
  // A SQL query to fetch time series, category series, or numeric series data.
  string sql = 2;
}
EOF

# Cloud Run v2 patches
go run . --file ${REPO_ROOT}/mockgcp/third_party/googleapis/google/cloud/run/v2/service.proto --message Service --mode append <<EOF

  // Optional. IAP settings on the Service.
  bool iap_enabled = 25 [(google.api.field_behavior) = OPTIONAL];

EOF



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

package sql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	api "google.golang.org/api/sqladmin/v1beta4"
	"google.golang.org/protobuf/encoding/protojson"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	computev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpclients/generated/google/cloud/sql/v1beta4"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"github.com/googleapis/gax-go/v2"
)

const ctrlName = "sqlinstance-controller"

// FieldMetadata encapsulates the state and logic for a field that can be unmanaged.
type FieldMetadata struct {
	// isUnmanaged tracks if the user has marked this field as unmanaged for a specific resource instance.
	isUnmanaged bool

	// preserveActualValue contains the specific logic to copy this field's value
	// from the live GCP resource (`actual`) to the outgoing API request payload (`out`).
	preserveActualValue func(out *api.DatabaseInstance, actual *api.DatabaseInstance)
}

var supportedUnmanageableFields = map[string]*FieldMetadata{
	"spec.instanceType": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			out.InstanceType = actual.InstanceType
		},
	},
	"spec.maintenanceVersion": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			out.MaintenanceVersion = actual.MaintenanceVersion
		},
	},
	"spec.settings.edition": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.Edition = actual.Settings.Edition
			}
		},
	},
	"spec.settings": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			out.Settings = actual.Settings
		},
	},
	"spec.settings.activationPolicy": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.ActivationPolicy = actual.Settings.ActivationPolicy
			}
		},
	},
	"spec.settings.backupConfiguration": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.BackupConfiguration = actual.Settings.BackupConfiguration
			}
		},
	},
	"spec.settings.connectorEnforcement": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.ConnectorEnforcement = actual.Settings.ConnectorEnforcement
			}
		},
	},
	"spec.settings.connectionPoolConfig": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.ConnectionPoolConfig = actual.Settings.ConnectionPoolConfig
			}
		},
	},
	"spec.settings.connectionPoolConfig.connectionPoolingEnabled": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.ConnectionPoolConfig != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.ConnectionPoolConfig == nil {
					out.Settings.ConnectionPoolConfig = &api.ConnectionPoolConfig{}
				}
				out.Settings.ConnectionPoolConfig.ConnectionPoolingEnabled = actual.Settings.ConnectionPoolConfig.ConnectionPoolingEnabled
			}
		},
	},
	"spec.settings.connectionPoolConfig.flags": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.ConnectionPoolConfig != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.ConnectionPoolConfig == nil {
					out.Settings.ConnectionPoolConfig = &api.ConnectionPoolConfig{}
				}
				out.Settings.ConnectionPoolConfig.Flags = actual.Settings.ConnectionPoolConfig.Flags
			}
		},
	},
	"spec.settings.dataCacheConfig": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.DataCacheConfig = actual.Settings.DataCacheConfig
			}
		},
	},
	"spec.settings.dataDiskProvisionedIops": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.DataDiskProvisionedIops = actual.Settings.DataDiskProvisionedIops
			}
		},
	},
	"spec.settings.dataDiskProvisionedThroughput": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.DataDiskProvisionedThroughput = actual.Settings.DataDiskProvisionedThroughput
			}
		},
	},
	"spec.settings.diskAutoresize": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.StorageAutoResize = actual.Settings.StorageAutoResize
			}
		},
	},
	"spec.settings.diskAutoresizeLimit": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.StorageAutoResizeLimit = actual.Settings.StorageAutoResizeLimit
			}
		},
	},
	"spec.settings.diskSize": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.DataDiskSizeGb = actual.Settings.DataDiskSizeGb
			}
		},
	},
	"spec.settings.diskType": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.DataDiskType = actual.Settings.DataDiskType
			}
		},
	},
	"spec.settings.ipConfiguration": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.IpConfiguration = actual.Settings.IpConfiguration
			}
		},
	},
	"spec.settings.locationPreference": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.LocationPreference = actual.Settings.LocationPreference
			}
		},
	},
	"spec.settings.pricingPlan": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				out.Settings.PricingPlan = actual.Settings.PricingPlan
			}
		},
	},
	"spec.settings.backupConfiguration.backupRetentionSettings": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				out.Settings.BackupConfiguration.BackupRetentionSettings = actual.Settings.BackupConfiguration.BackupRetentionSettings
			}
		},
	},
	"spec.settings.backupConfiguration.enabled": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				out.Settings.BackupConfiguration.Enabled = actual.Settings.BackupConfiguration.Enabled
			}
		},
	},
	"spec.settings.backupConfiguration.pointInTimeRecoveryEnabled": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				out.Settings.BackupConfiguration.PointInTimeRecoveryEnabled = actual.Settings.BackupConfiguration.PointInTimeRecoveryEnabled
			}
		},
	},
	"spec.settings.backupConfiguration.startTime": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				out.Settings.BackupConfiguration.StartTime = actual.Settings.BackupConfiguration.StartTime
			}
		},
	},
	"spec.settings.backupConfiguration.transactionLogRetentionDays": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				out.Settings.BackupConfiguration.TransactionLogRetentionDays = actual.Settings.BackupConfiguration.TransactionLogRetentionDays
			}
		},
	},
	"spec.settings.backupConfiguration.backupRetentionSettings.retainedBackups": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil && actual.Settings.BackupConfiguration.BackupRetentionSettings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				if out.Settings.BackupConfiguration.BackupRetentionSettings == nil {
					out.Settings.BackupConfiguration.BackupRetentionSettings = &api.BackupRetentionSettings{}
				}
				out.Settings.BackupConfiguration.BackupRetentionSettings.RetainedBackups = actual.Settings.BackupConfiguration.BackupRetentionSettings.RetainedBackups
			}
		},
	},
	"spec.settings.backupConfiguration.backupRetentionSettings.retentionUnit": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.BackupConfiguration != nil && actual.Settings.BackupConfiguration.BackupRetentionSettings != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.BackupConfiguration == nil {
					out.Settings.BackupConfiguration = &api.BackupConfiguration{}
				}
				if out.Settings.BackupConfiguration.BackupRetentionSettings == nil {
					out.Settings.BackupConfiguration.BackupRetentionSettings = &api.BackupRetentionSettings{}
				}
				out.Settings.BackupConfiguration.BackupRetentionSettings.RetentionUnit = actual.Settings.BackupConfiguration.BackupRetentionSettings.RetentionUnit
			}
		},
	},
	"spec.settings.dataCacheConfig.dataCacheEnabled": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.DataCacheConfig != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.DataCacheConfig == nil {
					out.Settings.DataCacheConfig = &api.DataCacheConfig{}
				}
				out.Settings.DataCacheConfig.DataCacheEnabled = actual.Settings.DataCacheConfig.DataCacheEnabled
			}
		},
	},
	"spec.settings.ipConfiguration.ipv4Enabled": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.IpConfiguration != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.IpConfiguration == nil {
					out.Settings.IpConfiguration = &api.IpConfiguration{}
				}
				out.Settings.IpConfiguration.Ipv4Enabled = actual.Settings.IpConfiguration.Ipv4Enabled
			}
		},
	},
	"spec.settings.locationPreference.zone": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.Settings != nil && actual.Settings.LocationPreference != nil {
				if out.Settings == nil {
					out.Settings = &api.Settings{}
				}
				if out.Settings.LocationPreference == nil {
					out.Settings.LocationPreference = &api.LocationPreference{}
				}
				out.Settings.LocationPreference.Zone = actual.Settings.LocationPreference.Zone
			}
		},
	},
	"spec.replicaConfiguration": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			out.ReplicaConfiguration = actual.ReplicaConfiguration
		},
	},
	"spec.replicaConfiguration.caCertificate": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.CaCertificate = actual.ReplicaConfiguration.MysqlReplicaConfiguration.CaCertificate
			}
		},
	},
	"spec.replicaConfiguration.clientCertificate": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.ClientCertificate = actual.ReplicaConfiguration.MysqlReplicaConfiguration.ClientCertificate
			}
		},
	},
	"spec.replicaConfiguration.clientKey": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.ClientKey = actual.ReplicaConfiguration.MysqlReplicaConfiguration.ClientKey
			}
		},
	},
	"spec.replicaConfiguration.connectRetryInterval": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.ConnectRetryInterval = actual.ReplicaConfiguration.MysqlReplicaConfiguration.ConnectRetryInterval
			}
		},
	},
	"spec.replicaConfiguration.dumpFilePath": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.DumpFilePath = actual.ReplicaConfiguration.MysqlReplicaConfiguration.DumpFilePath
			}
		},
	},
	"spec.replicaConfiguration.failoverTarget": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				out.ReplicaConfiguration.FailoverTarget = actual.ReplicaConfiguration.FailoverTarget
			}
		},
	},
	"spec.replicaConfiguration.masterHeartbeatPeriod": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.MasterHeartbeatPeriod = actual.ReplicaConfiguration.MysqlReplicaConfiguration.MasterHeartbeatPeriod
			}
		},
	},
	"spec.replicaConfiguration.password": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.Password = actual.ReplicaConfiguration.MysqlReplicaConfiguration.Password
			}
		},
	},
	"spec.replicaConfiguration.sslCipher": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.SslCipher = actual.ReplicaConfiguration.MysqlReplicaConfiguration.SslCipher
			}
		},
	},
	"spec.replicaConfiguration.username": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.Username = actual.ReplicaConfiguration.MysqlReplicaConfiguration.Username
			}
		},
	},
	"spec.replicaConfiguration.verifyServerCertificate": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicaConfiguration != nil && actual.ReplicaConfiguration.MysqlReplicaConfiguration != nil {
				if out.ReplicaConfiguration == nil {
					out.ReplicaConfiguration = &api.ReplicaConfiguration{}
				}
				if out.ReplicaConfiguration.MysqlReplicaConfiguration == nil {
					out.ReplicaConfiguration.MysqlReplicaConfiguration = &api.MySqlReplicaConfiguration{}
				}
				out.ReplicaConfiguration.MysqlReplicaConfiguration.VerifyServerCertificate = actual.ReplicaConfiguration.MysqlReplicaConfiguration.VerifyServerCertificate
			}
		},
	},
	"spec.replicationCluster": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			out.ReplicationCluster = actual.ReplicationCluster
		},
	},
	"spec.replicationCluster.failoverDrReplicaRef": {
		preserveActualValue: func(out *api.DatabaseInstance, actual *api.DatabaseInstance) {
			if actual.ReplicationCluster != nil {
				if out.ReplicationCluster == nil {
					out.ReplicationCluster = &api.ReplicationCluster{}
				}
				out.ReplicationCluster.FailoverDrReplicaName = actual.ReplicationCluster.FailoverDrReplicaName
			}
		},
	},
}

var sortedUnmanageableFieldPaths []string

func init() {
	// Pre-sort the keys for stable error messages.
	for path := range supportedUnmanageableFields {
		sortedUnmanageableFieldPaths = append(sortedUnmanageableFieldPaths, path)
	}
	sort.Strings(sortedUnmanageableFieldPaths)

	registry.RegisterModel(krm.SQLInstanceGVK, newSQLInstanceModel)
}

func newSQLInstanceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &sqlInstanceModel{config: config}, nil
}

type sqlInstanceModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &sqlInstanceModel{}

type sqlInstanceAdapter struct {
	kube       client.Reader
	projectID  string
	resourceID string

	desired *krm.SQLInstance
	actual  *api.DatabaseInstance

	sqlOperationsClient *api.OperationsService
	sqlInstancesClient  *api.InstancesService
	sqlUsersClient      *api.UsersService
	fieldMeta           map[string]*FieldMetadata
}

var _ directbase.Adapter = &sqlInstanceAdapter{}

func (m *sqlInstanceModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	kube := op.Reader
	obj := &krm.SQLInstance{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("converting to %T failed: %w", obj, err)
	}

	if err := common.NormalizeReferences(ctx, kube, obj, nil,
		common.SkipPath(".Spec.MasterInstanceRef", ".Spec.CloneSource.SQLInstanceRef", ".Spec.ReplicationCluster.FailoverDRReplicaRef"),
	); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	resourceID, err := refs.GetResourceID(u)
	if err != nil {
		return nil, err
	}
	obj.Spec.ResourceID = &resourceID

	projectID, ok := u.GetAnnotations()[k8s.ProjectIDAnnotation]
	if !ok {
		projectID = u.GetNamespace()
	}

	gcpClient, err := newGCPClient(ctx, m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}

	if obj.Spec.Settings.Edition != nil {
		edition := *obj.Spec.Settings.Edition
		if edition != "ENTERPRISE" && edition != "ENTERPRISE_PLUS" {
			return nil, fmt.Errorf("unrecognized edition %q; supported values are ENTERPRISE and ENTERPRISE_PLUS", edition)
		}
	}

	adapter := &sqlInstanceAdapter{
		kube:                kube,
		projectID:           projectID,
		resourceID:          resourceID,
		desired:             obj.DeepCopy(),
		sqlOperationsClient: gcpClient.sqlOperationsClient(),
		sqlInstancesClient:  gcpClient.sqlInstancesClient(),
		sqlUsersClient:      gcpClient.sqlUsersClient(),
		fieldMeta:           make(map[string]*FieldMetadata),
	}

	unmanaged := obj.GetAnnotations()[k8s.UnmanagedFieldsList]
	if unmanaged != "" {
		unmanagedFieldsList := strings.Split(unmanaged, ",")
		for _, fieldPath := range unmanagedFieldsList {
			field, supported := supportedUnmanageableFields[fieldPath]
			if !supported {
				return nil, fmt.Errorf("unmanaging field `%s` is not supported, supported fields are: %v", fieldPath, sortedUnmanageableFieldPaths)
			}

			newField := &FieldMetadata{
				isUnmanaged:         true,
				preserveActualValue: field.preserveActualValue,
			}

			adapter.fieldMeta[fieldPath] = newField
		}
	}
	return adapter, nil
}

func (m *sqlInstanceModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

func (a *sqlInstanceAdapter) Find(ctx context.Context) (bool, error) {
	if a.resourceID == "" {
		return false, nil
	}

	instance, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
	if direct.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	a.actual = instance

	log := klog.FromContext(ctx)
	log.V(2).Info("found SQLInstance", "actual", a.actual)

	return true, nil
}

func (a *sqlInstanceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating SQLInstance", "desired", a.desired)

	PreprocessDRForCreateIfEnabled(a.desired)

	if err := ResolveSQLInstanceRefs(ctx, a.kube, a.desired); err != nil {
		return err
	}

	if a.projectID == "" {
		return fmt.Errorf("project is empty")
	}
	if a.resourceID == "" {
		return fmt.Errorf("resourceID is empty")
	}

	if a.desired.Spec.CloneSource != nil {
		return a.cloneInstance(ctx, createOp)
	} else {
		// if the maitenance version is provided on CREATE, we need to break up the operation between
		// a create and a patch with the maintenance version
		maintenanceVersion := ""
		if a.desired.Spec.MaintenanceVersion != nil {
			maintenanceVersion = *a.desired.Spec.MaintenanceVersion
			a.desired.Spec.MaintenanceVersion = nil
		}

		// Cloud SQL rejects networkAttachmentUri on instances.insert; strip it before insert
		// and apply it in a follow-up Patch after instance creation.
		var savedNetworkAttachmentRef *computev1alpha1.ComputeNetworkAttachmentRef
		networkAttachmentURI := ""
		if a.desired.Spec.Settings.IpConfiguration != nil &&
			len(a.desired.Spec.Settings.IpConfiguration.PscConfig) > 0 &&
			a.desired.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef != nil {
			savedNetworkAttachmentRef = a.desired.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef
			networkAttachmentURI = InstanceNetworkAttachmentRefKRMToGCP(savedNetworkAttachmentRef)
			if networkAttachmentURI != "" {
				if !direct.ValueOf(a.desired.Spec.Settings.IpConfiguration.PscConfig[0].PscEnabled) {
					return fmt.Errorf("spec.settings.ipConfiguration.pscConfig[].networkAttachmentRef requires pscEnabled to be true")
				}
				a.desired.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef = nil
			}
		}

		if err := a.insertInstance(ctx, createOp); err != nil {
			return err
		}

		if maintenanceVersion != "" {
			a.desired.Spec.MaintenanceVersion = &maintenanceVersion
			newMaintDb := &api.DatabaseInstance{
				MaintenanceVersion: maintenanceVersion,
			}

			op, err := a.sqlInstancesClient.Patch(a.projectID, a.resourceID, newMaintDb).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("patching SQLInstance %s maintenanceVersion failed: %w", a.resourceID, err)
			}
			if err := a.pollForLROCompletion(ctx, op, "maintenanceVersion patch"); err != nil {
				return err
			}

			updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("getting SQLInstance %s failed: %w", a.resourceID, err)
			}

			log.V(2).Info("instance maintenanceVersion updated", "op", op, "instance", updated)
		}

		if networkAttachmentURI != "" {
			a.desired.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef = savedNetworkAttachmentRef
			patchDb := &api.DatabaseInstance{
				Settings: &api.Settings{
					IpConfiguration: &api.IpConfiguration{
						PscConfig: &api.PscConfig{
							NetworkAttachmentUri: networkAttachmentURI,
							ForceSendFields:      []string{"NetworkAttachmentUri"},
						},
					},
				},
			}

			op, err := a.sqlInstancesClient.Patch(a.projectID, a.resourceID, patchDb).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("patching SQLInstance %s networkAttachmentUri failed: %w", a.resourceID, err)
			}
			if err := a.pollForLROCompletion(ctx, op, "networkAttachmentUri patch"); err != nil {
				return err
			}

			updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("getting SQLInstance %s failed: %w", a.resourceID, err)
			}

			log.V(2).Info("instance networkAttachmentUri updated", "op", op, "instance", updated)

			status, err := SQLInstanceStatusGCPToKRM(updated)
			if err != nil {
				return fmt.Errorf("updating SQLInstance status failed: %w", err)
			}

			if err := a.SetLastModifiedCookie(ctx, createOp, updated); err != nil {
				return err
			}

			return setStatus(createOp.GetUnstructured(), status)
		}
		return nil
	}
}

func (a *sqlInstanceAdapter) cloneInstance(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	u := createOp.GetUnstructured()
	desiredGCP, err := SQLInstanceCloneKRMToGCP(a.desired)
	if err != nil {
		return err
	}

	sourceInstance := a.desired.Spec.CloneSource.SQLInstanceRef.External
	op, err := a.sqlInstancesClient.Clone(a.projectID, sourceInstance, desiredGCP).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("cloning SQLInstance %s failed: %w", a.desired.Name, err)
	}
	if err := a.pollForLROCompletion(ctx, op, "clone"); err != nil {
		return err
	}

	created, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("getting SQLInstance %s failed: %w", a.desired.Name, err)
	}

	log.V(2).Info("instance cloned", "op", op, "instance", created)

	status, err := SQLInstanceStatusGCPToKRM(created)
	if err != nil {
		return fmt.Errorf("updating SQLInstance status failed: %w", err)
	}

	if err := a.SetLastModifiedCookie(ctx, createOp, created); err != nil {
		return err
	}

	return setStatus(u, status)
}

func (a *sqlInstanceAdapter) isAuthorizedNetworksUnmanaged() bool {
	if settingsField, ok := a.fieldMeta["spec.settings"]; ok && settingsField.isUnmanaged {
		return true
	}
	if ipConfigField, ok := a.fieldMeta["spec.settings.ipConfiguration"]; ok && ipConfigField.isUnmanaged {
		return true
	}
	return false
}

func stripExpiredAuthorizedNetworks(instance *api.DatabaseInstance, now time.Time) []string {
	if instance == nil || instance.Settings == nil || instance.Settings.IpConfiguration == nil {
		return nil
	}
	var kept []*api.AclEntry
	var stripped []string
	for _, entry := range instance.Settings.IpConfiguration.AuthorizedNetworks {
		if entry == nil {
			continue
		}
		if isAclEntryExpired(entry, now) {
			summary := entry.Value
			if entry.Name != "" && entry.Value != "" {
				summary = fmt.Sprintf("%s (%s)", entry.Name, entry.Value)
			} else if entry.Name != "" {
				summary = entry.Name
			}
			if summary == "" {
				summary = entry.ExpirationTime
			}
			stripped = append(stripped, summary)
			continue
		}
		kept = append(kept, entry)
	}
	if len(stripped) > 0 {
		settingsCopy := *instance.Settings
		ipConfigCopy := *settingsCopy.IpConfiguration
		ipConfigCopy.AuthorizedNetworks = kept
		settingsCopy.IpConfiguration = &ipConfigCopy
		instance.Settings = &settingsCopy
	}
	return stripped
}

func (a *sqlInstanceAdapter) insertInstance(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	u := createOp.GetUnstructured()
	desiredGCP, err := SQLInstanceKRMToGCP(a.desired, a.actual, a.fieldMeta)
	if err != nil {
		return err
	}

	now := time.Now()
	if !a.isAuthorizedNetworksUnmanaged() {
		if stripped := stripExpiredAuthorizedNetworks(desiredGCP, now); len(stripped) > 0 {
			log.V(0).Info("ignoring expired authorizedNetworks entries; consider removing them from spec", "instance", a.resourceID, "expiredEntries", stripped)
		}
	}

	op, err := a.sqlInstancesClient.Insert(a.projectID, desiredGCP).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("creating SQLInstance %s failed: %w", a.desired.Name, err)
	}
	if err := a.pollForLROCompletion(ctx, op, "create"); err != nil {
		return err
	}

	created, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("getting SQLInstance %s failed: %w", a.desired.Name, err)
	}

	users, err := a.sqlUsersClient.List(a.projectID, a.resourceID).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("listing SQLInstance %s users failed: %w", a.desired.Name, err)
	}

	if users != nil {
		for _, user := range users.Items {
			if user.Name == "root" && strings.HasPrefix(created.DatabaseVersion, "MYSQL") {
				// Delete "root" user to match Terraform behavior, to improve default security.
				// Ref: https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance
				op, err := a.sqlUsersClient.Delete(a.projectID, a.resourceID).Context(ctx).Name(user.Name).Host(user.Host).Do()
				if err != nil {
					return fmt.Errorf("deleting SQLInstance %s root user failed: %w", a.desired.Name, err)
				}
				if err := a.pollForLROCompletion(ctx, op, "delete root user"); err != nil {
					return err
				}
			}
		}
	}

	log.V(2).Info("instance created", "op", op, "instance", created)

	status, err := SQLInstanceStatusGCPToKRM(created)
	if err != nil {
		return fmt.Errorf("updating SQLInstance status failed: %w", err)
	}

	if err := a.SetLastModifiedCookie(ctx, createOp, created); err != nil {
		return err
	}

	return setStatus(u, status)
}

func (a *sqlInstanceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	u := updateOp.GetUnstructured()

	log := klog.FromContext(ctx)
	log.V(2).Info("updating SQLInstance", "desired", a.desired)

	// This check must run before any of the early-return paths below (advanced DR
	// skip, last-modified-cookie match, empty diff), because they all report the
	// resource as Ready/UpToDate.
	// A FAILED instance only recovers when the user deletes it, so retrying Update
	// can't help. Report Ready=False and return nil instead of an error, so that
	// the resource is re-reconciled on the normal periodic schedule rather than
	// with exponential error backoff.
	if err := checkInstanceCanBeReconciled(a.projectID, a.actual); err != nil {
		status, convErr := SQLInstanceStatusGCPToKRM(a.actual)
		if convErr != nil {
			return fmt.Errorf("updating SQLInstance status failed: %w", convErr)
		}
		readyCondition := k8s.NewCustomReadyCondition(corev1.ConditionFalse, k8s.UpdateFailed, err.Error())
		return updateOp.UpdateStatus(ctx, status, &readyCondition)
	}

	if err := ResolveSQLInstanceRefs(ctx, a.kube, a.desired); err != nil {
		return err
	}

	desiredDRProto, err := SQLInstanceKRMToGCP(a.desired, a.actual, a.fieldMeta)
	if err != nil {
		return err
	}

	if ShouldSkipUpdateForAdvancedDR(a.desired, desiredDRProto, a.actual) {
		status, err := SQLInstanceStatusGCPToKRM(a.actual)
		if err != nil {
			return fmt.Errorf("updating SQLInstance status failed: %w", err)
		}
		return setStatus(u, status)
	}

	// Database version updates must be handled before checking the last modified cookie,
	// because version strings not yet modeled in the protobuf definition (e.g. newer PostgreSQL/MySQL versions)
	// unmarshal to SQL_DATABASE_VERSION_UNSPECIFIED (0) in toProto, causing cookie comparisons to falsely match.
	hasVersionChange := a.desired.Spec.DatabaseVersion != nil && *a.desired.Spec.DatabaseVersion != a.actual.DatabaseVersion
	if !hasVersionChange {
		if upToDate, err := a.CompareLastModifiedCookie(ctx, updateOp, a.actual); err == nil && upToDate {
			log.V(2).Info("resource is up to date (cookie match)", "name", a.resourceID)
			status, err := SQLInstanceStatusGCPToKRM(a.actual)
			if err != nil {
				return fmt.Errorf("updating SQLInstance status failed: %w", err)
			}
			return setStatus(u, status)
		}
	}

	// First, handle database version updates
	if a.desired.Spec.DatabaseVersion != nil && *a.desired.Spec.DatabaseVersion != a.actual.DatabaseVersion {
		newVersionDb := &api.DatabaseInstance{
			DatabaseVersion: direct.ValueOf(a.desired.Spec.DatabaseVersion),
		}

		{
			report := &structuredreporting.Diff{Object: u}
			report.AddField(".databaseVersion", a.actual.DatabaseVersion, a.desired.Spec.DatabaseVersion)
			structuredreporting.ReportDiff(ctx, report)
		}

		op, err := a.sqlInstancesClient.Patch(a.projectID, a.resourceID, newVersionDb).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("patching SQLInstance %s version failed: %w", a.resourceID, err)
		}
		if err := a.pollForLROCompletion(ctx, op, "version patch"); err != nil {
			return err
		}

		updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("getting SQLInstance %s failed: %w", a.resourceID, err)
		}

		log.V(2).Info("instance version updated", "op", op, "instance", updated)

		a.actual = updated
	}

	isEditionUnmanaged := false
	if editionField, ok := a.fieldMeta["spec.settings.edition"]; ok {
		isEditionUnmanaged = editionField.isUnmanaged
	}
	isSettingsUnmanaged := false
	if settingsField, ok := a.fieldMeta["spec.settings"]; ok {
		isSettingsUnmanaged = settingsField.isUnmanaged
	}
	isEditionUnmanaged = isEditionUnmanaged || isSettingsUnmanaged

	// Next, handle database edition updates
	if !isEditionUnmanaged {
		desiredEdition := "ENTERPRISE" // Default value
		if a.desired.Spec.Settings.Edition != nil {
			desiredEdition = *a.desired.Spec.Settings.Edition
		}

		actualEdition := "ENTERPRISE" // Default value
		if a.actual.Settings.Edition != "" {
			actualEdition = a.actual.Settings.Edition
		}

		if desiredEdition != actualEdition {
			newEditionDb := &api.DatabaseInstance{
				Settings: &api.Settings{
					Edition: direct.ValueOf(&desiredEdition),
					// ENTERPRISE_PLUS edition has limitations on the allowable set of tiers that can be used. Therefore, when
					// modifying the edition, we should also allow modifications to the tier at the same time, so that the
					// user can update from an invalid tier to a valid tier (when going from ENTERPRISE -> ENTERPRISE_PLUS).
					Tier: a.desired.Spec.Settings.Tier,
				},
			}

			{
				report := &structuredreporting.Diff{Object: u}
				report.AddField(".settings.edition", actualEdition, desiredEdition)
				structuredreporting.ReportDiff(ctx, report)
			}

			op, err := a.sqlInstancesClient.Patch(a.projectID, a.resourceID, newEditionDb).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("patching SQLInstance %s edition failed: %w", a.resourceID, err)
			}
			if err := a.pollForLROCompletion(ctx, op, "edition patch"); err != nil {
				return err
			}

			updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("getting SQLInstance %s failed: %w", a.resourceID, err)
			}

			log.V(2).Info("instance edition updated", "op", op, "instance", updated)

			a.actual = updated
		}
	}

	isMaintenanceVersionUnmanaged := false
	if mvField, ok := a.fieldMeta["spec.maintenanceVersion"]; ok {
		isMaintenanceVersionUnmanaged = mvField.isUnmanaged
	}

	// we also need to handle maintenanceVersion updates separately ...
	if maintenanceVersion := direct.ValueOf(a.desired.Spec.MaintenanceVersion); !isMaintenanceVersionUnmanaged && maintenanceVersion != "" && maintenanceVersion != a.actual.MaintenanceVersion {
		newMaintDb := &api.DatabaseInstance{
			MaintenanceVersion: maintenanceVersion,
		}

		{
			report := &structuredreporting.Diff{Object: u}
			report.AddField(".maintenanceVersion", a.actual.MaintenanceVersion, a.desired.Spec.MaintenanceVersion)
			structuredreporting.ReportDiff(ctx, report)
		}

		op, err := a.sqlInstancesClient.Patch(a.projectID, a.resourceID, newMaintDb).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("patching SQLInstance %s maintenanceVersion failed: %w", a.resourceID, err)
		}
		if err := a.pollForLROCompletion(ctx, op, "maintenanceVersion patch"); err != nil {
			return err
		}

		updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("getting SQLInstance %s failed: %w", a.resourceID, err)
		}

		log.V(2).Info("instance maintenanceVersion updated", "op", op, "instance", updated)
	}

	// Finally, update rest of the fields
	desiredGCP, err := SQLInstanceKRMToGCP(a.desired, a.actual, a.fieldMeta)
	if err != nil {
		return err
	}

	now := time.Now()
	if !a.isAuthorizedNetworksUnmanaged() {
		if stripped := stripExpiredAuthorizedNetworks(desiredGCP, now); len(stripped) > 0 {
			log.V(0).Info("ignoring expired authorizedNetworks entries; consider removing them from spec", "instance", a.resourceID, "expiredEntries", stripped)
		}
	}

	instanceForStatus := a.actual

	if instanceDiff := DiffInstancesAt(desiredGCP, a.actual, now); instanceDiff.HasDiff() {
		updateOp.RecordUpdatingEvent()
		instanceDiff.Object = u

		{
			structuredreporting.ReportDiff(ctx, instanceDiff)
		}

		op, err := a.sqlInstancesClient.Update(a.projectID, desiredGCP.Name, desiredGCP).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("updating SQLInstance %s failed: %w", desiredGCP.Name, err)
		}
		if err := a.pollForLROCompletion(ctx, op, "update"); err != nil {
			return err
		}

		updated, err := a.sqlInstancesClient.Get(a.projectID, a.resourceID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("getting SQLInstance %s failed: %w", desiredGCP.Name, err)
		}

		log.V(2).Info("instance updated", "op", op, "instance", updated)
		instanceForStatus = updated
	}

	status, err := SQLInstanceStatusGCPToKRM(instanceForStatus)
	if err != nil {
		return fmt.Errorf("updating SQLInstance status failed: %w", err)
	}

	if err := a.SetLastModifiedCookie(ctx, updateOp, instanceForStatus); err != nil {
		return err
	}

	return setStatus(u, status)
}

func (a *sqlInstanceAdapter) SetLastModifiedCookie(ctx context.Context, op directbase.Operation, actual *api.DatabaseInstance) error {
	finalDesiredGCP, err := SQLInstanceKRMToGCP(a.desired, actual, a.fieldMeta)
	if err != nil {
		return err
	}
	finalDesiredProto, err := a.toProto(ctx, finalDesiredGCP)
	if err != nil {
		return err
	}
	finalActualProto, err := a.toProto(ctx, actual)
	if err != nil {
		return err
	}
	if err := op.SetLastModifiedCookie(ctx, finalDesiredProto, finalActualProto); err != nil {
		return err
	}
	return nil
}

func (a *sqlInstanceAdapter) CompareLastModifiedCookie(ctx context.Context, op directbase.Operation, actual *api.DatabaseInstance) (bool, error) {
	if a.desired.Spec.DatabaseVersion != nil && *a.desired.Spec.DatabaseVersion != actual.DatabaseVersion {
		return false, nil
	}
	if a.desired.Spec.Settings.DataDiskProvisionedIops != nil && (actual.Settings == nil || direct.ValueOf(a.desired.Spec.Settings.DataDiskProvisionedIops) != actual.Settings.DataDiskProvisionedIops) {
		return false, nil
	}
	if a.desired.Spec.Settings.DataDiskProvisionedThroughput != nil && (actual.Settings == nil || direct.ValueOf(a.desired.Spec.Settings.DataDiskProvisionedThroughput) != actual.Settings.DataDiskProvisionedThroughput) {
		return false, nil
	}
	desiredGCP, err := SQLInstanceKRMToGCP(a.desired, actual, a.fieldMeta)
	if err != nil {
		return false, err
	}
	desiredProto, err := a.toProto(ctx, desiredGCP)
	if err != nil {
		return false, err
	}
	actualProto, err := a.toProto(ctx, actual)
	if err != nil {
		return false, err
	}
	return op.CompareLastModifiedCookie(desiredProto, actualProto)
}

// Delete implements the Adapter interface.
func (a *sqlInstanceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting SQLInstance", "actual", a.actual)

	op, err := a.sqlInstancesClient.Delete(a.projectID, a.resourceID).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent SQLInstance, assuming it was already deleted", "name", a.resourceID)
			return true, nil
		}
		return false, fmt.Errorf("deleting SQLInstance %s failed: %w", a.resourceID, err)
	}
	if err := a.pollForLROCompletion(ctx, op, "delete"); err != nil {
		return false, err
	}

	log.V(2).Info("deleted SQLInstance", "op", op)

	return true, nil
}

func (a *sqlInstanceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("SQLInstance %q not found", a.resourceID)
	}

	sqlInstance, err := SQLInstanceGCPToKRM(a.actual)
	if err != nil {
		return nil, fmt.Errorf("converting SQLInstance from API failed: %w", err)
	}

	sqlInstanceObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(sqlInstance)
	if err != nil {
		return nil, fmt.Errorf("converting SQLInstance spec to unstructured failed: %w", err)
	}

	u := &unstructured.Unstructured{
		Object: sqlInstanceObj,
	}
	u.SetName(a.resourceID)
	u.SetGroupVersionKind(krm.SQLInstanceGVK)

	return u, nil
}

func (a *sqlInstanceAdapter) pollForLROCompletion(ctx context.Context, op *api.Operation, verb string) error {
	log := klog.FromContext(ctx)
	var err error
	opName := op.Name

	pollingBackoff := gax.Backoff{
		Initial:    time.Second,
		Max:        time.Minute,
		Multiplier: 2,
	}
	for {
		log.V(2).Info("polling", "op", op)

		if op.Status == "DONE" {
			if op.Error != nil && len(op.Error.Errors) > 0 {
				var errMsgs []string
				for _, opErr := range op.Error.Errors {
					switch {
					case opErr.Code != "" && opErr.Message != "":
						errMsgs = append(errMsgs, fmt.Sprintf("%s: %s", opErr.Code, opErr.Message))
					case opErr.Message != "":
						errMsgs = append(errMsgs, opErr.Message)
					case opErr.Code != "":
						errMsgs = append(errMsgs, opErr.Code)
					}
				}
				if len(errMsgs) == 0 {
					errMsgs = append(errMsgs, "unknown error")
				}
				return fmt.Errorf("SQLInstance %s %s operation %s failed: %s", a.resourceID, verb, opName, strings.Join(errMsgs, "; "))
			}
			break
		}
		if err := gax.Sleep(ctx, pollingBackoff.Pause()); err != nil {
			return fmt.Errorf("waiting for SQLInstance %s %s failed: %w", a.resourceID, verb, err)
		}
		op, err = a.sqlOperationsClient.Get(a.projectID, opName).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("getting SQLInstance %s %s operation %s failed: %w", a.resourceID, verb, opName, err)
		}
	}

	// A Cloud SQL operation that fails still finishes with status DONE; the failure
	// (for example ERROR_STOCKOUT) is only reported in op.Error.
	if err := sqlOperationError(op); err != nil {
		return fmt.Errorf("SQLInstance %s %s operation %s failed: %w", a.resourceID, verb, op.Name, err)
	}

	return nil
}

// sqlOperationError returns an error describing the failure of a completed Cloud SQL
// operation, or nil if the operation succeeded.
func sqlOperationError(op *api.Operation) error {
	if op == nil || op.Error == nil {
		return nil
	}
	var details []string
	for _, e := range op.Error.Errors {
		if e == nil {
			continue
		}
		details = append(details, fmt.Sprintf("%s: %s", e.Code, e.Message))
	}
	if len(details) == 0 {
		return errors.New("operation reported an error without details")
	}
	return errors.New(strings.Join(details, "; "))
}

// sqlInstanceStateFailed is the state GCP leaves an instance in when its creation
// fails (for example with ERROR_STOCKOUT) or a fatal error occurs during maintenance.
const sqlInstanceStateFailed = "FAILED"

// checkInstanceCanBeReconciled returns an error if the instance is in a state in which
// GCP rejects updates and the resource must not be reported as Ready.
func checkInstanceCanBeReconciled(projectID string, instance *api.DatabaseInstance) error {
	if instance == nil || instance.State != sqlInstanceStateFailed {
		return nil
	}
	return fmt.Errorf("instance %q is in state %s and cannot be reconciled; this usually means that instance creation failed (for example with ERROR_STOCKOUT) or that a fatal error occurred during maintenance. "+
		"Run `gcloud sql operations list --instance=%s --project=%s` for details. "+
		"To recover, delete the failed instance (deleting this SQLInstance does this, unless its deletion policy is abandon) and re-apply the SQLInstance",
		instance.Name, instance.State, instance.Name, projectID)
}

func (a *sqlInstanceAdapter) toProto(ctx context.Context, instance *api.DatabaseInstance) (*pb.DatabaseInstance, error) {
	if instance == nil {
		return nil, nil
	}

	// The GCP API Go library often has more fields than our proto.
	// We marshal to JSON and then unmarshal into the proto, discarding unknown fields.
	j, err := json.Marshal(instance)
	if err != nil {
		return nil, fmt.Errorf("marshalling api to json: %w", err)
	}

	// Mask out fields that are not in the proto
	var m map[string]any
	if err := json.Unmarshal(j, &m); err != nil {
		return nil, fmt.Errorf("unmarshalling api to map: %w", err)
	}
	delete(m, "satisfiesPzi")
	if settings, ok := m["settings"].(map[string]any); ok {
		if bc, ok := settings["backupConfiguration"].(map[string]any); ok {
			delete(bc, "backupTier")
		}
	}
	j, err = json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("marshalling map to json: %w", err)
	}

	out := &pb.DatabaseInstance{}
	unmarshalOptions := protojson.UnmarshalOptions{
		// We use DiscardUnknown because the GCP API often has more fields than our proto.
		// For example, satisfiesPzi and backupTier are not in the proto but are in the API.
		// We explicitly delete some known fields above, but DiscardUnknown is more robust
		// against new fields being added to the GCP API.
		DiscardUnknown: true,
	}
	if err := unmarshalOptions.Unmarshal(j, out); err != nil {
		return nil, fmt.Errorf("unmarshalling json to proto %v: %w", out.ProtoReflect().Descriptor().FullName(), err)
	}
	return out, nil
}

func setStatus(u *unstructured.Unstructured, typedStatus any) error {
	status, err := runtime.DefaultUnstructuredConverter.ToUnstructured(typedStatus)
	if err != nil {
		return fmt.Errorf("converting status to unstructured failed: %w", err)
	}

	old, _, _ := unstructured.NestedMap(u.Object, "status")
	if old != nil {
		status["conditions"] = old["conditions"]
		status["observedGeneration"] = old["observedGeneration"]
	}

	u.Object["status"] = status

	return nil
}

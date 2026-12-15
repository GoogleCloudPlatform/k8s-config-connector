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

// +tool:controller
// proto.service: google.cloud.dataproc.v1.ClusterController
// proto.message: google.cloud.dataproc.v1.Cluster
// crd.type: DataprocCluster
// crd.version: v1beta1

package dataproc

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	dataproc "cloud.google.com/go/dataproc/v2/apiv1"
	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.DataprocClusterGVK, NewDataprocClusterModel)
}

func NewDataprocClusterModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &dataprocClusterModel{config: *config}, nil
}

var _ directbase.Model = &dataprocClusterModel{}

type dataprocClusterModel struct {
	config config.ControllerConfig
}

func (m *dataprocClusterModel) client(ctx context.Context) (*dataproc.ClusterControllerClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	return dataproc.NewClusterControllerRESTClient(ctx, opts...)
}

func (m *dataprocClusterModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DataprocCluster{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	// Always call common.NormalizeReferences to resolve any resource references:
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	id, err := krm.GetIdentity(ctx, reader, obj)
	if err != nil {
		return nil, err
	}
	clusterID, ok := id.(*krm.DataprocClusterIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", id)
	}

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &dataprocClusterAdapter{
		gcpClient: gcpClient,
		id:        clusterID,
		desired:   obj,
	}, nil
}

func (m *dataprocClusterModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

var _ directbase.Adapter = &dataprocClusterAdapter{}

type dataprocClusterAdapter struct {
	gcpClient *dataproc.ClusterControllerClient
	id        *krm.DataprocClusterIdentity
	desired   *krm.DataprocCluster
	actual    *pb.Cluster
}

func (a *dataprocClusterAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting dataproc cluster", "name", a.id)

	req := &pb.GetClusterRequest{
		ProjectId:   a.id.Project,
		Region:      a.id.Region,
		ClusterName: a.id.Cluster,
	}
	actual, err := a.gcpClient.GetCluster(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting dataproc cluster %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *dataprocClusterAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating dataproc cluster", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	cluster := DataprocClusterSpec_v1beta1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	cluster.ClusterName = a.id.Cluster
	cluster.ProjectId = a.id.Project

	cluster.Labels = label.GCPLabels(a.desired)

	req := &pb.CreateClusterRequest{
		ProjectId: a.id.Project,
		Region:    a.id.Region,
		Cluster:   cluster,
	}
	op, err := a.gcpClient.CreateCluster(ctx, req)
	if err != nil {
		return fmt.Errorf("creating dataproc cluster %s: %w", a.id.String(), err)
	}

	log.V(2).Info("waiting for dataproc cluster creation", "name", a.id)
	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for dataproc cluster %s creation: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully created dataproc cluster in gcp", "name", a.id)

	latest, err := a.gcpClient.GetCluster(ctx, &pb.GetClusterRequest{
		ProjectId:   a.id.Project,
		Region:      a.id.Region,
		ClusterName: a.id.Cluster,
	})
	if err != nil {
		return fmt.Errorf("getting latest dataproc cluster after creation: %w", err)
	}

	return a.updateStatus(ctx, createOp, latest)
}

func (a *dataprocClusterAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating dataproc cluster", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	cluster := DataprocClusterSpec_v1beta1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	cluster.ClusterName = a.id.Cluster
	cluster.ProjectId = a.id.Project

	cluster.Labels = label.GCPLabels(a.desired)

	// Populate defaults to avoid false drift
	alignClusterForUpdate(cluster, a.actual, a.desired, a.id.Project)

	// todo: replace CompareProtoMessageStructuredDiff with CompareBrownfieldSpec
	// Compute the diff using common.CompareProtoMessageStructuredDiff
	paths, diffs, err := common.CompareProtoMessageStructuredDiff(cluster, a.actual, common.BasicDiff)
	if err != nil {
		return fmt.Errorf("comparing cluster spec: %w", err)
	}

	// Filter out any paths that are not mutable on update.
	// Only allow the following paths in the updateMask:
	allowedPaths := map[string]bool{
		"labels":                             true,
		"config.worker_config.num_instances": true,
		"config.secondary_worker_config.num_instances":                        true,
		"config.autoscaling_config.policy_uri":                                true,
		"config.lifecycle_config.auto_delete_ttl":                             true,
		"config.lifecycle_config.auto_delete_time":                            true,
		"config.lifecycle_config.idle_delete_ttl":                             true,
		"config.security_config.identity_config.user_service_account_mapping": true,
	}

	for path := range paths {
		if !allowedPaths[path] {
			return fmt.Errorf("field %s is immutable", path)
		}
	}

	if len(paths) == 0 {
		log.V(2).Info("no diff detected, skipping update", "name", a.id)
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	pathsList := paths.UnsortedList()
	sort.Strings(pathsList)
	updateMask := &fieldmaskpb.FieldMask{
		Paths: pathsList,
	}

	// Strip output-only fields before sending update request to GCP
	if cluster.Config != nil {
		if cluster.Config.MasterConfig != nil {
			cluster.Config.MasterConfig.ManagedGroupConfig = nil
			cluster.Config.MasterConfig.InstanceNames = nil
			cluster.Config.MasterConfig.InstanceReferences = nil
		}
		if cluster.Config.WorkerConfig != nil {
			cluster.Config.WorkerConfig.ManagedGroupConfig = nil
			cluster.Config.WorkerConfig.InstanceNames = nil
			cluster.Config.WorkerConfig.InstanceReferences = nil
		}
		if cluster.Config.SecondaryWorkerConfig != nil {
			cluster.Config.SecondaryWorkerConfig.ManagedGroupConfig = nil
			cluster.Config.SecondaryWorkerConfig.InstanceNames = nil
			cluster.Config.SecondaryWorkerConfig.InstanceReferences = nil
		}
	}

	req := &pb.UpdateClusterRequest{
		ProjectId:   a.id.Project,
		Region:      a.id.Region,
		ClusterName: a.id.Cluster,
		Cluster:     cluster,
		UpdateMask:  updateMask,
	}
	op, err := a.gcpClient.UpdateCluster(ctx, req)
	if err != nil {
		return fmt.Errorf("updating dataproc cluster %s: %w", a.id.String(), err)
	}

	log.V(2).Info("waiting for dataproc cluster update", "name", a.id)
	_, err = op.Wait(ctx)
	if err != nil {
		if reflect.ValueOf(err).Kind() == reflect.Pointer && reflect.ValueOf(err).IsNil() {
			meta, _ := op.Metadata()
			if meta != nil && meta.GetStatus() != nil {
				return fmt.Errorf("waiting for dataproc cluster %s update: %s (state: %s, innerState: %s)", a.id.String(), meta.GetStatus().GetDetails(), meta.GetStatus().GetState(), meta.GetStatus().GetInnerState())
			}
			return fmt.Errorf("waiting for dataproc cluster %s update: operation failed", a.id.String())
		}
		return fmt.Errorf("waiting for dataproc cluster %s update: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully updated dataproc cluster", "name", a.id)

	latest, err := a.gcpClient.GetCluster(ctx, &pb.GetClusterRequest{
		ProjectId:   a.id.Project,
		Region:      a.id.Region,
		ClusterName: a.id.Cluster,
	})
	if err != nil {
		return fmt.Errorf("getting latest dataproc cluster after update: %w", err)
	}

	return a.updateStatus(ctx, updateOp, latest)
}

func (a *dataprocClusterAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting dataproc cluster", "name", a.id)

	req := &pb.DeleteClusterRequest{
		ProjectId:   a.id.Project,
		Region:      a.id.Region,
		ClusterName: a.id.Cluster,
	}
	op, err := a.gcpClient.DeleteCluster(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting dataproc cluster %s: %w", a.id.String(), err)
	}

	log.V(2).Info("waiting for dataproc cluster deletion", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		return false, fmt.Errorf("waiting for dataproc cluster %s deletion: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted dataproc cluster", "name", a.id)

	return true, nil
}

// Export implements the Adapter interface.
func (a *dataprocClusterAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	log := klog.FromContext(ctx)

	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}

	obj := &krm.DataprocCluster{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DataprocClusterSpec_v1beta1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = &parent.ProjectRef{External: a.id.Project}
	obj.Spec.Location = a.id.Region
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.Cluster)
	u.SetGroupVersionKind(krm.DataprocClusterGVK)

	log.Info("exported object", "obj", u, "gvk", u.GroupVersionKind())
	return u, nil
}

func (a *dataprocClusterAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Cluster) error {
	mapCtx := &direct.MapContext{}
	status := DataprocClusterStatus_v1beta1_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(krm.DataprocClusterIdentityFormatRelative.ToString(*a.id))
	return op.UpdateStatus(ctx, status, nil)
}

func alignAuxiliaryNodeGroups(desired, actual []*pb.AuxiliaryNodeGroup, zoneUri string) []*pb.AuxiliaryNodeGroup {
	if desired == nil {
		return actual
	}
	actualByID := make(map[string]*pb.AuxiliaryNodeGroup)
	for _, act := range actual {
		if act.NodeGroupId != "" {
			actualByID[act.NodeGroupId] = act
		}
	}

	for i, des := range desired {
		var act *pb.AuxiliaryNodeGroup
		if des.NodeGroupId != "" {
			act = actualByID[des.NodeGroupId]
		} else if i < len(actual) {
			act = actual[i]
			des.NodeGroupId = act.NodeGroupId
		}
		if act == nil {
			continue
		}
		if des.NodeGroup == nil {
			des.NodeGroup = act.NodeGroup
			continue
		}
		if act.NodeGroup == nil {
			continue
		}
		if des.NodeGroup.Name == "" {
			des.NodeGroup.Name = act.NodeGroup.Name
		}
		if des.NodeGroup.Labels == nil {
			des.NodeGroup.Labels = act.NodeGroup.Labels
		}
		des.NodeGroup.NodeGroupConfig = alignInstanceGroupConfig(des.NodeGroup.NodeGroupConfig, act.NodeGroup.NodeGroupConfig, zoneUri)
	}
	return desired
}

func alignInstanceGroupConfig(desired, actual *pb.InstanceGroupConfig, zoneUri string) *pb.InstanceGroupConfig {
	if desired == nil {
		return actual
	}
	if actual == nil {
		return desired
	}
	if desired.ImageUri == "" {
		desired.ImageUri = actual.ImageUri
	}
	if desired.MachineTypeUri == "" {
		desired.MachineTypeUri = actual.MachineTypeUri
	} else if !strings.HasPrefix(desired.MachineTypeUri, "https://") && zoneUri != "" {
		desired.MachineTypeUri = fmt.Sprintf("%s/machineTypes/%s", zoneUri, desired.MachineTypeUri)
	}
	if desired.DiskConfig == nil {
		desired.DiskConfig = actual.DiskConfig
	} else if actual.DiskConfig != nil {
		if desired.DiskConfig.BootDiskSizeGb == 0 {
			desired.DiskConfig.BootDiskSizeGb = actual.DiskConfig.BootDiskSizeGb
		}
		if desired.DiskConfig.BootDiskType == "" {
			desired.DiskConfig.BootDiskType = actual.DiskConfig.BootDiskType
		}
	}
	if desired.Preemptibility == pb.InstanceGroupConfig_PREEMPTIBILITY_UNSPECIFIED {
		desired.Preemptibility = actual.Preemptibility
	}
	if desired.MinCpuPlatform == "" {
		desired.MinCpuPlatform = actual.MinCpuPlatform
	}
	if desired.Accelerators == nil {
		desired.Accelerators = actual.Accelerators
	}
	if desired.InstanceNames == nil {
		desired.InstanceNames = actual.InstanceNames
	}
	if desired.StartupConfig == nil {
		desired.StartupConfig = actual.StartupConfig
	}
	if desired.ManagedGroupConfig == nil {
		desired.ManagedGroupConfig = actual.ManagedGroupConfig
	}
	if desired.InstanceReferences == nil {
		desired.InstanceReferences = actual.InstanceReferences
	}
	return desired
}

func alignClusterForUpdate(cluster, actual *pb.Cluster, desired *krm.DataprocCluster, projectID string) {
	if actual == nil {
		return
	}
	// Preserve system labels (e.g. goog-dataproc-*) from actual if not explicitly set
	if actual.Labels != nil {
		if cluster.Labels == nil {
			cluster.Labels = make(map[string]string)
		}
		for k, v := range actual.Labels {
			if strings.HasPrefix(k, "goog-") || strings.HasPrefix(k, "go-") {
				if _, ok := cluster.Labels[k]; !ok {
					cluster.Labels[k] = v
				}
			}
		}
	}
	if cluster.Config == nil {
		cluster.Config = actual.Config
	} else if actual.Config != nil {
		if cluster.Config.ClusterType == pb.ClusterConfig_CLUSTER_TYPE_UNSPECIFIED {
			cluster.Config.ClusterType = actual.Config.ClusterType
		}
		if cluster.Config.ConfigBucket == "" {
			cluster.Config.ConfigBucket = actual.Config.ConfigBucket
		}
		if cluster.Config.TempBucket == "" {
			cluster.Config.TempBucket = actual.Config.TempBucket
		}
		if cluster.Config.GceClusterConfig == nil {
			cluster.Config.GceClusterConfig = actual.Config.GceClusterConfig
		} else if actual.Config.GceClusterConfig != nil {
			if cluster.Config.GceClusterConfig.Metadata == nil {
				cluster.Config.GceClusterConfig.Metadata = actual.Config.GceClusterConfig.Metadata
			}
			if cluster.Config.GceClusterConfig.ServiceAccountScopes == nil {
				cluster.Config.GceClusterConfig.ServiceAccountScopes = actual.Config.GceClusterConfig.ServiceAccountScopes
			}
			if cluster.Config.GceClusterConfig.NetworkUri == "" {
				cluster.Config.GceClusterConfig.NetworkUri = actual.Config.GceClusterConfig.NetworkUri
			}
			if cluster.Config.GceClusterConfig.ShieldedInstanceConfig == nil {
				cluster.Config.GceClusterConfig.ShieldedInstanceConfig = actual.Config.GceClusterConfig.ShieldedInstanceConfig
			}
			if cluster.Config.GceClusterConfig.InternalIpOnly == nil {
				cluster.Config.GceClusterConfig.InternalIpOnly = actual.Config.GceClusterConfig.InternalIpOnly
			}
			if cluster.Config.GceClusterConfig.ZoneUri == "" {
				cluster.Config.GceClusterConfig.ZoneUri = actual.Config.GceClusterConfig.ZoneUri
			} else if desired.Spec.Config != nil && desired.Spec.Config.GceClusterConfig != nil {
				// Convert Zone to ZoneUri
				cluster.Config.GceClusterConfig.ZoneUri = fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/zones/%s", projectID, direct.ValueOf(desired.Spec.Config.GceClusterConfig.Zone))
			}
			if cluster.Config.GceClusterConfig.SubnetworkUri == "" {
				cluster.Config.GceClusterConfig.SubnetworkUri = actual.Config.GceClusterConfig.SubnetworkUri
			}
			if cluster.Config.GceClusterConfig.ServiceAccount == "" {
				cluster.Config.GceClusterConfig.ServiceAccount = actual.Config.GceClusterConfig.ServiceAccount
			}
			if cluster.Config.GceClusterConfig.Tags == nil {
				cluster.Config.GceClusterConfig.Tags = actual.Config.GceClusterConfig.Tags
			}
			if cluster.Config.GceClusterConfig.ReservationAffinity == nil {
				cluster.Config.GceClusterConfig.ReservationAffinity = actual.Config.GceClusterConfig.ReservationAffinity
			}
			if cluster.Config.GceClusterConfig.NodeGroupAffinity == nil {
				cluster.Config.GceClusterConfig.NodeGroupAffinity = actual.Config.GceClusterConfig.NodeGroupAffinity
			}
			if cluster.Config.GceClusterConfig.ConfidentialInstanceConfig == nil {
				cluster.Config.GceClusterConfig.ConfidentialInstanceConfig = actual.Config.GceClusterConfig.ConfidentialInstanceConfig
			}
			if len(cluster.Config.GceClusterConfig.ResourceManagerTags) == 0 {
				cluster.Config.GceClusterConfig.ResourceManagerTags = actual.Config.GceClusterConfig.ResourceManagerTags
			}
		}
		if cluster.Config.EndpointConfig == nil {
			cluster.Config.EndpointConfig = actual.Config.EndpointConfig
		}
		if cluster.Config.EncryptionConfig == nil {
			cluster.Config.EncryptionConfig = actual.Config.EncryptionConfig
		}
		if cluster.Config.MetastoreConfig == nil {
			cluster.Config.MetastoreConfig = actual.Config.MetastoreConfig
		}
		if cluster.Config.DataprocMetricConfig == nil {
			cluster.Config.DataprocMetricConfig = actual.Config.DataprocMetricConfig
		}
		if cluster.Config.InitializationActions == nil {
			cluster.Config.InitializationActions = actual.Config.InitializationActions
		}
		if cluster.Config.SoftwareConfig == nil {
			cluster.Config.SoftwareConfig = actual.Config.SoftwareConfig
		} else if actual.Config.SoftwareConfig != nil {
			if cluster.Config.SoftwareConfig.OptionalComponents == nil {
				cluster.Config.SoftwareConfig.OptionalComponents = []pb.Component{}
			}
			if cluster.Config.SoftwareConfig.ImageVersion == "" {
				cluster.Config.SoftwareConfig.ImageVersion = actual.Config.SoftwareConfig.ImageVersion
			}
			if cluster.Config.SoftwareConfig.Properties == nil {
				cluster.Config.SoftwareConfig.Properties = actual.Config.SoftwareConfig.Properties
			} else {
				// Merge user-specified values and service defaults.
				for key, value := range actual.Config.SoftwareConfig.Properties {
					cluster.Config.SoftwareConfig.Properties[key] = value
				}
			}
		}
		// For MasterConfig, it is immutable
		var zoneUri string
		if actual.Config.GceClusterConfig != nil {
			zoneUri = actual.Config.GceClusterConfig.ZoneUri
		}
		cluster.Config.MasterConfig = alignInstanceGroupConfig(cluster.Config.MasterConfig, actual.Config.MasterConfig, zoneUri)

		// For WorkerConfig: only NumInstances is mutable, so copy other fields (like MachineTypeUri, DiskConfig, etc.)
		cluster.Config.WorkerConfig = alignInstanceGroupConfig(cluster.Config.WorkerConfig, actual.Config.WorkerConfig, zoneUri)

		// For SecondaryWorkerConfig: only NumInstances is mutable
		cluster.Config.SecondaryWorkerConfig = alignInstanceGroupConfig(cluster.Config.SecondaryWorkerConfig, actual.Config.SecondaryWorkerConfig, zoneUri)
		if cluster.Config.SecondaryWorkerConfig != nil {
			if cluster.Config.SecondaryWorkerConfig.IsPreemptible == false {
				cluster.Config.SecondaryWorkerConfig.IsPreemptible = true
			}
			if cluster.Config.SecondaryWorkerConfig.ManagedGroupConfig == nil && actual.Config.SecondaryWorkerConfig != nil {
				cluster.Config.SecondaryWorkerConfig.ManagedGroupConfig = actual.Config.SecondaryWorkerConfig.ManagedGroupConfig
			}
		}
		// For SecurityConfig: only UserServiceAccountMapping is mutable
		if cluster.Config.SecurityConfig == nil {
			cluster.Config.SecurityConfig = actual.Config.SecurityConfig
		} else if cluster.Config.SecurityConfig.IdentityConfig == nil && actual.Config.SecurityConfig != nil {
			cluster.Config.SecurityConfig.IdentityConfig = actual.Config.SecurityConfig.IdentityConfig
		}

		cluster.Config.AuxiliaryNodeGroups = alignAuxiliaryNodeGroups(cluster.Config.AuxiliaryNodeGroups, actual.Config.AuxiliaryNodeGroups, zoneUri)
	}

	// Align output-only fields of the top-level pb.Cluster
	cluster.Status = actual.Status
	cluster.StatusHistory = actual.StatusHistory
	cluster.ClusterUuid = actual.ClusterUuid
	cluster.Metrics = actual.Metrics
}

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

// +generated:controller
// krm.group: dataproc.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DataprocNodeGroup

package dataproc

import (
	"context"
	"fmt"
	"path"
	"strings"

	gcp "cloud.google.com/go/dataproc/v2/apiv1"
	dataprocpb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1alpha1"
	dataprocv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.DataprocNodeGroupGVK, NewNodeGroupModel)
}

func NewNodeGroupModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelNodeGroup{config: *config}, nil
}

var _ directbase.Model = &modelNodeGroup{}

type modelNodeGroup struct {
	config config.ControllerConfig
}

func (m *modelNodeGroup) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DataprocNodeGroup{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DataprocNodeGroupIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &NodeGroupAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelNodeGroup) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dataproc.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DataprocNodeGroupIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &NodeGroupAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelNodeGroup) client(ctx context.Context) (*gcp.NodeGroupControllerClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewNodeGroupControllerRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building NodeGroup client: %w", err)
	}
	return gcpClient, err
}

type NodeGroupAdapter struct {
	id        *krm.DataprocNodeGroupIdentity
	gcpClient *gcp.NodeGroupControllerClient
	desired   *krm.DataprocNodeGroup
	actual    *dataprocpb.NodeGroup
}

var _ directbase.Adapter = &NodeGroupAdapter{}

// Find retrieves the GCP resource.
func (a *NodeGroupAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting NodeGroup", "name", a.id)

	req := &dataprocpb.GetNodeGroupRequest{
		Name: a.id.String(),
	}
	nodegrouppb, err := a.gcpClient.GetNodeGroup(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting NodeGroup %q: %w", a.id, err)
	}

	a.actual = nodegrouppb
	return true, nil
}

// Create acquires/adopts an existing node group bootstrapped via parent DataprocCluster's spec.config.auxiliaryNodeGroups.
// Standalone creation is not supported by Dataproc API.
func (a *NodeGroupAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("acquiring NodeGroup", "name", a.id)

	if a.actual == nil {
		req := &dataprocpb.GetNodeGroupRequest{
			Name: a.id.String(),
		}
		nodegrouppb, err := a.gcpClient.GetNodeGroup(ctx, req)
		if err != nil {
			if direct.IsNotFound(err) {
				return fmt.Errorf("DataprocNodeGroup %q not found in GCP: standalone creation of node groups is not allowed by Dataproc; the node group must be created via the parent DataprocCluster's spec.config.auxiliaryNodeGroups", a.id)
			}
			return fmt.Errorf("getting NodeGroup %q: %w", a.id, err)
		}
		a.actual = nodegrouppb
	}

	return a.reconcile(ctx, createOp)
}

// Update updates the resource in GCP (resizing spec.nodeGroupConfig.numInstances if modified).
func (a *NodeGroupAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	return a.reconcile(ctx, updateOp)
}

type operation interface {
	directbase.Operation
	GetUnstructured() *unstructured.Unstructured
}

func (a *NodeGroupAdapter) reconcile(ctx context.Context, op operation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("reconciling NodeGroup", "name", a.id)

	desiredNumInstances := int32(0)
	hasDesiredNumInstances := false
	if a.desired.Spec.NodeGroupConfig != nil && a.desired.Spec.NodeGroupConfig.NumInstances != nil {
		desiredNumInstances = *a.desired.Spec.NodeGroupConfig.NumInstances
		hasDesiredNumInstances = true
	}
	actualNumInstances := int32(0)
	if a.actual.GetNodeGroupConfig() != nil {
		actualNumInstances = a.actual.GetNodeGroupConfig().GetNumInstances()
	}
	needsResize := hasDesiredNumInstances && desiredNumInstances != actualNumInstances

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DataprocNodeGroupSpec_v1alpha1_FromProto,
		DataprocNodeGroupSpec_v1alpha1_ToProto,
		func(ctx context.Context, pb *dataprocpb.NodeGroup) error {
			if err := a.normalize(ctx, pb); err != nil {
				return err
			}
			if needsResize && pb.GetNodeGroupConfig() != nil {
				pb.GetNodeGroupConfig().NumInstances = desiredNumInstances
			}
			return nil
		},
	)
	if err != nil {
		return err
	}

	if report.HasDiff() {
		report.Object = op.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating DataprocNodeGroup is not supported for modified fields %v; only spec.nodeGroupConfig.numInstances can be resized", updateMask.Paths)
	}

	if needsResize {
		diff := &structuredreporting.Diff{
			Controller: k8s.ReconcilerTypeDirect,
			Object:     op.GetUnstructured(),
		}
		diff.AddProtoField("node_group_config.num_instances", nil, actualNumInstances, desiredNumInstances)
		structuredreporting.ReportDiff(ctx, diff)

		log.V(2).Info("resizing NodeGroup", "name", a.id, "from", actualNumInstances, "to", desiredNumInstances)
		req := &dataprocpb.ResizeNodeGroupRequest{
			Name: a.id.String(),
			Size: desiredNumInstances,
		}
		resizeOp, err := a.gcpClient.ResizeNodeGroup(ctx, req)
		if err != nil {
			return fmt.Errorf("resizing NodeGroup %s: %w", a.id, err)
		}
		log.V(2).Info("waiting for NodeGroup resize", "name", a.id)
		if _, err := resizeOp.Wait(ctx); err != nil {
			return fmt.Errorf("NodeGroup %s waiting resize: %w", a.id, err)
		}
		log.V(2).Info("successfully resized NodeGroup", "name", a.id)

		latest, err := a.gcpClient.GetNodeGroup(ctx, &dataprocpb.GetNodeGroupRequest{Name: a.id.String()})
		if err != nil {
			return fmt.Errorf("getting latest NodeGroup after resize: %w", err)
		}
		a.actual = latest
	}

	return a.setStatus(ctx, op, a.actual)
}

func (a *NodeGroupAdapter) normalize(ctx context.Context, pb *dataprocpb.NodeGroup) error {
	if pb == nil {
		return nil
	}
	if cfg := pb.GetNodeGroupConfig(); cfg != nil {
		if cfg.MachineTypeUri != "" {
			cfg.MachineTypeUri = path.Base(cfg.MachineTypeUri)
		}
		if cfg.DiskConfig != nil && cfg.DiskConfig.BootDiskType != "" {
			cfg.DiskConfig.BootDiskType = path.Base(cfg.DiskConfig.BootDiskType)
		}
	}
	if pb.Labels != nil {
		for k := range pb.Labels {
			if strings.HasPrefix(k, "goog-dataproc-") {
				delete(pb.Labels, k)
			}
		}
	}
	return nil
}

func (a *NodeGroupAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *dataprocpb.NodeGroup) error {
	status := &krm.DataprocNodeGroupStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DataprocNodeGroupObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *NodeGroupAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DataprocNodeGroup{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DataprocNodeGroupSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &dataprocv1beta1.DataprocClusterRef{External: a.id.ParentString()}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.NodeGroup)
	u.SetGroupVersionKind(krm.DataprocNodeGroupGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *NodeGroupAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for NodeGroup, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}

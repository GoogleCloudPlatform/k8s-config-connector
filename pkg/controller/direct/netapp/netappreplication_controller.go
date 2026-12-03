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
// krm.group: netapp.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: NetappReplication

package netapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/netapp/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/netapp/apiv1"
	netapppb "cloud.google.com/go/netapp/apiv1/netapppb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.NetappReplicationGVK, NewReplicationModel)
}

func NewReplicationModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelReplication{config: *config}, nil
}

var _ directbase.Model = &modelReplication{}

type modelReplication struct {
	config config.ControllerConfig
}

func (m *modelReplication) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.NetappReplication{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.NetappReplicationIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get netapp GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ReplicationAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelReplication) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//netapp.googleapis.com/") {
		return nil, nil
	}
	id := &krm.NetappReplicationIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ReplicationAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelReplication) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Replication client: %w", err)
	}
	return gcpClient, err
}

type ReplicationAdapter struct {
	id        *krm.NetappReplicationIdentity
	gcpClient *gcp.Client
	desired   *krm.NetappReplication
	actual    *netapppb.Replication
}

var _ directbase.Adapter = &ReplicationAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ReplicationAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Replication", "name", a.id)

	req := &netapppb.GetReplicationRequest{
		Name: a.id.String(),
	}
	replicationpb, err := a.gcpClient.GetReplication(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Replication %q: %w", a.id, err)
	}

	a.actual = replicationpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ReplicationAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Replication", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := NetappReplicationSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &netapppb.CreateReplicationRequest{
		Parent:        a.id.ParentString(),
		ReplicationId: a.id.Replication,
		Replication:   resource,
	}
	op, err := a.gcpClient.CreateReplication(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Replication %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Replication %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created Replication", "name", a.id)

	for created.GetState() == netapppb.Replication_CREATING {
		log.V(2).Info("waiting for Replication to reach READY state", "name", a.id, "state", created.GetState())
		time.Sleep(5 * time.Second)
		created, err = a.gcpClient.GetReplication(ctx, &netapppb.GetReplicationRequest{Name: a.id.String()})
		if err != nil {
			return fmt.Errorf("getting Replication %s while waiting for READY: %w", a.id, err)
		}
	}

	status := &krm.NetappReplicationStatus{}
	status.ObservedState = NetappReplicationObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ReplicationAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Replication", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		NetappReplicationSpec_FromProto,
		NetappReplicationSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = a.id.String()
		req := &netapppb.UpdateReplicationRequest{
			UpdateMask:  updateMask,
			Replication: resource,
		}
		op, err := a.gcpClient.UpdateReplication(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Replication %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Replication %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Replication", "name", a.id)
	}

	status := &krm.NetappReplicationStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = NetappReplicationObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ReplicationAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.NetappReplication{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(NetappReplicationSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.NetappReplicationGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ReplicationAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Replication", "name", a.id)

	actual := a.actual
	if actual == nil {
		var err error
		actual, err = a.gcpClient.GetReplication(ctx, &netapppb.GetReplicationRequest{Name: a.id.String()})
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("getting Replication %s before delete: %w", a.id, err)
		}
	}

	for actual.GetState() == netapppb.Replication_CREATING || actual.GetMirrorState() == netapppb.Replication_PREPARING {
		log.V(2).Info("waiting for Replication to finish preparing before delete", "name", a.id)
		time.Sleep(5 * time.Second)
		var err error
		actual, err = a.gcpClient.GetReplication(ctx, &netapppb.GetReplicationRequest{Name: a.id.String()})
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("getting Replication %s while waiting for READY: %w", a.id, err)
		}
	}

	if actual.GetMirrorState() != netapppb.Replication_STOPPED {
		log.V(2).Info("stopping Replication before delete", "name", a.id)
		stopOp, err := a.gcpClient.StopReplication(ctx, &netapppb.StopReplicationRequest{
			Name:  a.id.String(),
			Force: true,
		})
		if err != nil {
			if !direct.IsNotFound(err) {
				return false, fmt.Errorf("stopping Replication %s: %w", a.id, err)
			}
		} else {
			if _, err := stopOp.Wait(ctx); err != nil {
				if !direct.IsNotFound(err) && !strings.Contains(err.Error(), "missing \"value\" field") {
					return false, fmt.Errorf("waiting for Replication %s to stop: %w", a.id, err)
				}
			}
		}
	}

	destVol := actual.GetDestinationVolume()
	req := &netapppb.DeleteReplicationRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteReplication(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent Replication, assuming it was already deleted", "name", a.id)
		} else {
			return false, fmt.Errorf("deleting Replication %s: %w", a.id, err)
		}
	} else {
		log.V(2).Info("successfully deleted Replication", "name", a.id)
		err = op.Wait(ctx)
		if err != nil {
			if !direct.IsNotFound(err) && !strings.Contains(err.Error(), "missing \"value\" field") {
				return false, fmt.Errorf("waiting delete Replication %s: %w", a.id, err)
			}
		}
	}

	if destVol != "" {
		log.V(2).Info("deleting destination Volume created by Replication", "destinationVolume", destVol)
		delVolOp, err := a.gcpClient.DeleteVolume(ctx, &netapppb.DeleteVolumeRequest{
			Name:  destVol,
			Force: true,
		})
		if err != nil {
			if !direct.IsNotFound(err) {
				log.V(2).Info("warning: failed to delete destination volume", "destinationVolume", destVol, "error", err)
			}
		} else {
			if err := delVolOp.Wait(ctx); err != nil {
				if !direct.IsNotFound(err) && !strings.Contains(err.Error(), "missing \"value\" field") {
					log.V(2).Info("warning: waiting to delete destination volume", "destinationVolume", destVol, "error", err)
				}
			}
		}
	}

	return true, nil
}

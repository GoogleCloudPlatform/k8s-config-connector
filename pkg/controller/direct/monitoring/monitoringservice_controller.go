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

package monitoring

import (
	"context"
	"fmt"
	"sort"
	"strings"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	pb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/monitoring/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/export"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func init() {
	registry.RegisterModel(krm.MonitoringServiceGVK, newMonitoringServiceModel)
}

func newMonitoringServiceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &monitoringServiceModel{config: config}, nil
}

type monitoringServiceModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &monitoringServiceModel{}

type monitoringServiceAdapter struct {
	id      *krm.MonitoringServiceIdentity
	desired *krm.MonitoringService
	actual  *pb.Service
	client  *monitoring.ServiceMonitoringClient
	reader  client.Reader
}

var _ directbase.Adapter = &monitoringServiceAdapter{}

func (m *monitoringServiceModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	kube := op.Reader

	obj := &krm.MonitoringService{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, kube)
	if err != nil {
		return nil, err
	}

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}
	client, err := gcpClient.newServiceMonitoringClient(ctx)
	if err != nil {
		return nil, err
	}

	return &monitoringServiceAdapter{
		id:      id.(*krm.MonitoringServiceIdentity),
		desired: obj,
		client:  client,
		reader:  kube,
	}, nil
}

func (m *monitoringServiceModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// Format: //monitoring.googleapis.com/projects/PROJECT_ID/services/SERVICE_ID
	if !strings.HasPrefix(url, "//monitoring.googleapis.com/") {
		return nil, nil
	}

	id := &krm.MonitoringServiceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}

	if id.Service == "" {
		return nil, nil
	}

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}
	client, err := gcpClient.newServiceMonitoringClient(ctx)
	if err != nil {
		return nil, err
	}
	return &monitoringServiceAdapter{
		id:     id,
		client: client,
	}, nil
}

func (a *monitoringServiceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)

	if a.id.Service == "" {
		return false, nil
	}

	req := &pb.GetServiceRequest{
		Name: a.id.String(),
	}
	found, err := a.client.GetService(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting MonitoringService %q: %w", a.id.String(), err)
	}

	log.V(2).Info("found MonitoringService", "name", found.GetName())
	a.actual = found
	return true, nil
}

func (a *monitoringServiceAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*pb.Service, error) {
	if a.desired == nil {
		return nil, fmt.Errorf("desired KRM object is nil")
	}

	if a.reader != nil {
		if err := common.NormalizeReferences(ctx, a.reader, a.desired, nil); err != nil {
			return nil, fmt.Errorf("normalizing references: %w", err)
		}
	}

	mapCtx := &direct.MapContext{}
	desired := MonitoringServiceSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	// Brownfield direct controllers map GCP labels from Kubernetes metadata.labels
	if u != nil {
		desired.UserLabels = label.GCPLabels(u)
	} else if a.desired != nil {
		desired.UserLabels = label.NewGCPLabelsFromK8sLabels(a.desired.GetLabels())
	}

	return desired, nil
}

func (a *monitoringServiceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	u := createOp.GetUnstructured()

	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	parent := fmt.Sprintf("projects/%s", a.id.Project)
	req := &pb.CreateServiceRequest{
		Parent:    parent,
		ServiceId: a.id.Service,
		Service:   desired,
	}

	log.V(2).Info("creating MonitoringService", "parent", req.GetParent(), "serviceId", req.GetServiceId())
	created, err := a.client.CreateService(ctx, req)
	if err != nil {
		return fmt.Errorf("creating MonitoringService %s: %w", a.id.String(), err)
	}
	log.V(2).Info("created MonitoringService", "name", created.GetName())
	a.actual = created

	return a.updateStatus(ctx, createOp, a.actual)
}

func (a *monitoringServiceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	u := updateOp.GetUnstructured()

	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	normalize := func(ctx context.Context, p *pb.Service) error {
		p.Name = ""
		return nil
	}

	diff, updateMask, err := common.CompareBrownfieldSpecAndLabels(
		ctx,
		u,
		&a.desired.Spec,
		a.actual,
		"user_labels",
		MonitoringServiceSpec_FromProto,
		MonitoringServiceSpec_ToProto,
		normalize,
	)
	if err != nil {
		return fmt.Errorf("comparing %s: %w", a.id.String(), err)
	}

	if updateMask != nil && len(updateMask.Paths) > 0 {
		diff.Object = u
		structuredreporting.ReportDiff(ctx, diff)

		// The Cloud Monitoring Service API updateMask requires camelCase paths:
		// "displayName", "telemetry.resourceName", and "userLabels".
		var gcpPaths []string
		for _, p := range updateMask.Paths {
			switch p {
			case "display_name", "displayName":
				gcpPaths = append(gcpPaths, "displayName")
			case "telemetry.resource_name", "telemetry.resourceName", "telemetry":
				gcpPaths = append(gcpPaths, "telemetry.resourceName")
			case "user_labels", "userLabels":
				gcpPaths = append(gcpPaths, "userLabels")
			default:
				gcpPaths = append(gcpPaths, p)
			}
		}
		sort.Strings(gcpPaths)
		updateMask.Paths = gcpPaths

		desired.Name = a.id.String()
		req := &pb.UpdateServiceRequest{
			Service:    desired,
			UpdateMask: updateMask,
		}
		log.V(2).Info("updating MonitoringService", "name", req.GetService().GetName(), "updateMask", req.GetUpdateMask())
		updated, err := a.client.UpdateService(ctx, req)
		if err != nil {
			return fmt.Errorf("updating MonitoringService %s: %w", a.id.String(), err)
		}
		log.V(2).Info("updated MonitoringService", "name", updated.GetName())
		a.actual = updated
	}

	return a.updateStatus(ctx, updateOp, a.actual)
}

func (a *monitoringServiceAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Service) error {
	status := &krm.MonitoringServiceStatus{}
	return op.UpdateStatus(ctx, status, nil)
}

func (a *monitoringServiceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() need to be called before Export()")
	}

	mapCtx := &direct.MapContext{}
	spec := MonitoringServiceSpec_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	spec.ProjectRef = refs.ProjectRef{
		External: "projects/" + a.id.Project,
	}
	spec.ResourceID = direct.LazyPtr(a.id.Service)

	obj := &krm.MonitoringService{
		Spec: *spec,
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.Service)
	u.SetGroupVersionKind(krm.MonitoringServiceGVK)

	export.SetProjectID(u, a.id.Project)
	export.SetLabels(u, a.actual.UserLabels)

	return u, nil
}

func (a *monitoringServiceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting MonitoringService", "name", a.id.String())

	req := &pb.DeleteServiceRequest{
		Name: a.id.String(),
	}
	err := a.client.DeleteService(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("deleting MonitoringService %s: %w", a.id.String(), err)
	}
	log.V(2).Info("deleted MonitoringService", "name", a.id.String())
	return true, nil
}

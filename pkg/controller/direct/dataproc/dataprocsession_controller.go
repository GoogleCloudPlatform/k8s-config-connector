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
// proto.service: google.cloud.dataproc.v1.SessionController
// proto.message: google.cloud.dataproc.v1.Session
// crd.type: DataprocSession
// crd.version: v1alpha1

package dataproc

import (
	"context"
	"fmt"
	"strings"

	dataproc "cloud.google.com/go/dataproc/v2/apiv1"
	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.DataprocSessionGVK, NewDataprocSessionModel)
}

func NewDataprocSessionModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &sessionModel{config: *config}, nil
}

var _ directbase.Model = &sessionModel{}

type sessionModel struct {
	config config.ControllerConfig
}

func (m *sessionModel) client(ctx context.Context, projectID string) (*dataproc.SessionControllerClient, error) {
	opts, err := m.config.RESTClientOptions(config.WithResourceProject(projectID))
	if err != nil {
		return nil, err
	}

	gcpClient, err := dataproc.NewSessionControllerRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building dataproc session client: %w", err)
	}

	return gcpClient, err
}

func (m *sessionModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DataprocSession{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	sessionID, ok := id.(*krm.DataprocSessionIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", id)
	}

	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	gcpClient, err := m.client(ctx, sessionID.Project)
	if err != nil {
		return nil, err
	}

	mapCtx := &direct.MapContext{}
	desired := DataprocSessionSpec_v1alpha1_ToProto(mapCtx, &obj.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Name = sessionID.String()
	if desired.Labels == nil {
		desired.Labels = make(map[string]string)
	}
	for k, v := range label.GCPLabels(obj) {
		desired.Labels[k] = v
	}

	return &sessionAdapter{
		gcpClient: gcpClient,
		id:        sessionID,
		desired:   desired,
		obj:       obj,
	}, nil
}

func (m *sessionModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

type sessionAdapter struct {
	gcpClient *dataproc.SessionControllerClient
	id        *krm.DataprocSessionIdentity
	desired   *pb.Session
	obj       *krm.DataprocSession
	actual    *pb.Session
}

var _ directbase.Adapter = &sessionAdapter{}

func (a *sessionAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting dataproc session", "name", a.id)

	req := &pb.GetSessionRequest{Name: a.id.String()}
	actual, err := a.gcpClient.GetSession(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting dataproc session %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *sessionAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating dataproc session", "name", a.id)

	req := &pb.CreateSessionRequest{
		Parent:    a.id.ParentString(),
		Session:   a.desired,
		SessionId: a.id.Session,
	}
	op, err := a.gcpClient.CreateSession(ctx, req)
	if err != nil {
		return fmt.Errorf("creating dataproc session %s: %w", a.id.String(), err)
	}
	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for dataproc session %s creation: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully created dataproc session in gcp", "name", a.id)

	getReq := &pb.GetSessionRequest{Name: a.id.String()}
	latest, err := a.gcpClient.GetSession(ctx, getReq)
	if err != nil {
		return fmt.Errorf("getting dataproc session %s after creation: %w", a.id.String(), err)
	}

	return a.updateStatus(ctx, createOp, latest)
}

func compareSession(ctx context.Context, obj *krm.DataprocSession, actual *pb.Session) (*common.SpecDiffResult[*pb.Session], error) {
	return common.CompareSpecifiedSpec(
		ctx,
		&obj.Spec,
		actual,
		DataprocSessionSpec_v1alpha1_FromProto,
		DataprocSessionSpec_v1alpha1_ToProto,
		func(ctx context.Context, p *pb.Session) error {
			if p == nil {
				return nil
			}
			if p.Labels != nil {
				for k := range p.Labels {
					if strings.HasPrefix(k, "goog-dataproc-") {
						delete(p.Labels, k)
					}
				}
			}
			for k, v := range label.GCPLabels(obj) {
				if p.Labels == nil {
					p.Labels = make(map[string]string)
				}
				if _, ok := p.Labels[k]; !ok {
					p.Labels[k] = v
				}
			}
			return nil
		},
	)
}

func (a *sessionAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating dataproc session", "name", a.id)

	diffRes, err := compareSession(ctx, a.obj, a.actual)
	if err != nil {
		return err
	}

	if !diffRes.Empty() {
		diff := diffRes.Diff
		if diff == nil {
			diff = &structuredreporting.Diff{
				Controller: k8s.ReconcilerTypeDirect,
			}
		}
		diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diff)
		return fmt.Errorf("DataprocSession is immutable and cannot be updated")
	}

	return a.updateStatus(ctx, updateOp, a.actual)
}

func (a *sessionAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting dataproc session", "name", a.id)

	req := &pb.DeleteSessionRequest{Name: a.id.String()}
	op, err := a.gcpClient.DeleteSession(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting dataproc session %s: %w", a.id.String(), err)
	}
	_, err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting for dataproc session %s deletion: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted dataproc session", "name", a.id)

	return true, nil
}

func (a *sessionAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Session) error {
	mapCtx := &direct.MapContext{}
	status := &krm.DataprocSessionStatus{}
	status.ObservedState = DataprocSessionObservedState_v1alpha1_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export implements the Adapter interface.
func (a *sessionAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	log := klog.FromContext(ctx)

	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}

	obj := &krm.DataprocSession{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DataprocSessionSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = &v1beta1.ProjectRef{External: a.id.Project}
	obj.Spec.Location = &a.id.Location
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.Session)
	u.SetGroupVersionKind(krm.DataprocSessionGVK)

	log.Info("exported object", "obj", u, "gvk", u.GroupVersionKind())
	return u, nil
}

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
// krm.group: apihub.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: APIHubStyleGuide

package apihub

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apihub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/apihub/apiv1"
	apihubpb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.APIHubStyleGuideGVK, NewStyleGuideModel, registry.CannotBeDeleted())
}

func NewStyleGuideModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelStyleGuide{config: *config}, nil
}

var _ directbase.Model = &modelStyleGuide{}

type modelStyleGuide struct {
	config config.ControllerConfig
}

func (m *modelStyleGuide) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.APIHubStyleGuide{}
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
	id := i.(*krm.APIHubStyleGuideIdentity)

	// Get apihub GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &StyleGuideAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelStyleGuide) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//apihub.googleapis.com/") {
		return nil, nil
	}
	id := &krm.APIHubStyleGuideIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &StyleGuideAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelStyleGuide) client(ctx context.Context) (*gcp.LintingClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewLintingRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building StyleGuide client: %w", err)
	}
	return gcpClient, err
}

type StyleGuideAdapter struct {
	id        *krm.APIHubStyleGuideIdentity
	gcpClient *gcp.LintingClient
	desired   *krm.APIHubStyleGuide
	actual    *apihubpb.StyleGuide
}

var _ directbase.Adapter = &StyleGuideAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *StyleGuideAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting StyleGuide", "name", a.id)

	req := &apihubpb.GetStyleGuideRequest{
		Name: a.id.String(),
	}
	styleguidepb, err := a.gcpClient.GetStyleGuide(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting StyleGuide %q: %w", a.id, err)
	}

	contentsReq := &apihubpb.GetStyleGuideContentsRequest{
		Name: a.id.String(),
	}
	contents, err := a.gcpClient.GetStyleGuideContents(ctx, contentsReq)
	if err != nil && !direct.IsNotFound(err) {
		return false, fmt.Errorf("getting StyleGuide contents %q: %w", a.id, err)
	}
	styleguidepb.Contents = contents

	a.actual = styleguidepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *StyleGuideAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) StyleGuide", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := APIHubStyleGuideSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &apihubpb.UpdateStyleGuideRequest{
		StyleGuide: resource,
	}
	_, err := a.gcpClient.UpdateStyleGuide(ctx, req)
	if err != nil {
		return fmt.Errorf("creating StyleGuide %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created StyleGuide", "name", a.id)

	status := &krm.APIHubStyleGuideStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *StyleGuideAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating StyleGuide", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		APIHubStyleGuideSpec_FromProto,
		APIHubStyleGuideSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	// Compare contents: StyleGuide.contents is marked INPUT_ONLY in the proto, so
	// CompareGreenfieldSpec skips it. Compare it manually against a.actual.Contents
	// (which was populated in Find() via GetStyleGuideContents).
	if a.desired.Spec.Contents != nil {
		desiredContents := StyleGuideContents_ToProto(&direct.MapContext{}, a.desired.Spec.Contents)
		actualContents := a.actual.GetContents()
		if actualContents == nil ||
			!bytes.Equal(desiredContents.GetContents(), actualContents.GetContents()) ||
			desiredContents.GetMimeType() != actualContents.GetMimeType() {
			if updateMask == nil {
				updateMask = &fieldmaskpb.FieldMask{}
			}
			if !slices.Contains(updateMask.Paths, "contents") {
				updateMask.Paths = append(updateMask.Paths, "contents")
				slices.Sort(updateMask.Paths)
			}
			report.AddField("contents", actualContents, desiredContents)
		}
	}

	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = a.id.String()
		req := &apihubpb.UpdateStyleGuideRequest{
			UpdateMask: updateMask,
			StyleGuide: resource,
		}
		_, err = a.gcpClient.UpdateStyleGuide(ctx, req)
		if err != nil {
			return fmt.Errorf("updating StyleGuide %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated StyleGuide", "name", a.id)
	}

	status := &krm.APIHubStyleGuideStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *StyleGuideAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.APIHubStyleGuide{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(APIHubStyleGuideSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.APIHubPluginRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.APIHubStyleGuideGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *StyleGuideAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for StyleGuide, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}

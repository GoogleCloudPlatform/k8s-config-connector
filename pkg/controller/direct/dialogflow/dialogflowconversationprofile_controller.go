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
// krm.group: dialogflow.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DialogflowConversationProfile

package dialogflow

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/dialogflow/apiv2"
	dialogflowpb "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowConversationProfileGVK, NewConversationProfileModel)
}

func NewConversationProfileModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelConversationProfile{config: *config}, nil
}

var _ directbase.Model = &modelConversationProfile{}

type modelConversationProfile struct {
	config config.ControllerConfig
}

func (m *modelConversationProfile) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowConversationProfile{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DialogflowConversationProfileIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get dialogflow GCP client
	gcpClient, err := m.client(ctx, id.Project, id.Location)
	if err != nil {
		return nil, err
	}
	return &ConversationProfileAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelConversationProfile) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowConversationProfileIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Project, id.Location)
	if err != nil {
		return nil, err
	}
	return &ConversationProfileAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelConversationProfile) client(ctx context.Context, projectID, location string) (*gcp.ConversationProfilesClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions(config.WithDefaultQuotaProject(projectID))
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com:443", location)))
	}
	gcpClient, err := gcp.NewConversationProfilesRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ConversationProfile client: %w", err)
	}
	return gcpClient, err
}

type ConversationProfileAdapter struct {
	id        *krm.DialogflowConversationProfileIdentity
	gcpClient *gcp.ConversationProfilesClient
	desired   *krm.DialogflowConversationProfile
	actual    *dialogflowpb.ConversationProfile
}

var _ directbase.Adapter = &ConversationProfileAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ConversationProfileAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ConversationProfile", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &dialogflowpb.GetConversationProfileRequest{
		Name: a.id.String(),
	}
	conversationprofilepb, err := a.gcpClient.GetConversationProfile(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ConversationProfile %q: %w", a.id, err)
	}

	a.actual = conversationprofilepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ConversationProfileAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ConversationProfile", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DialogflowConversationProfileSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &dialogflowpb.CreateConversationProfileRequest{
		Parent:              a.id.ParentString(),
		ConversationProfile: resource,
	}
	created, err := a.gcpClient.CreateConversationProfile(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ConversationProfile %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created ConversationProfile", "name", a.id)

	status := &krm.DialogflowConversationProfileStatus{}
	status.ObservedState = DialogflowConversationProfileObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	parsedID := &krm.DialogflowConversationProfileIdentity{}
	if err := parsedID.FromExternal(created.Name); err != nil {
		return err
	}
	a.id.ConversationProfile = parsedID.ConversationProfile
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ConversationProfileAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ConversationProfile", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowConversationProfileSpec_FromProto,
		DialogflowConversationProfileSpec_ToProto,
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
		req := &dialogflowpb.UpdateConversationProfileRequest{
			UpdateMask:          updateMask,
			ConversationProfile: resource,
		}
		updated, err = a.gcpClient.UpdateConversationProfile(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ConversationProfile %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ConversationProfile", "name", a.id)
	}

	status := &krm.DialogflowConversationProfileStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DialogflowConversationProfileObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ConversationProfileAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowConversationProfile{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowConversationProfileSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DialogflowConversationProfileGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ConversationProfileAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ConversationProfile", "name", a.id)

	req := &dialogflowpb.DeleteConversationProfileRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteConversationProfile(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent ConversationProfile, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting ConversationProfile %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted ConversationProfile", "name", a.id)
	return true, nil
}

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
// krm.group: dialogflowcx.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DialogflowCXIntent

package dialogflowcx

import (
	"context"
	"fmt"
	"strings"

	gcp "cloud.google.com/go/dialogflow/cx/apiv3"
	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/export"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowCXIntentGVK, NewIntentModel)
}

func NewIntentModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIntent{config: *config}, nil
}

var _ directbase.Model = &modelIntent{}

type modelIntent struct {
	config config.ControllerConfig
}

func (m *modelIntent) client(ctx context.Context, location string) (*gcp.IntentsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewIntentsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Intents REST client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelIntent) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowCXIntent{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DialogflowCXIntentIdentity)

	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &IntentAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelIntent) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowCXIntentIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &IntentAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type IntentAdapter struct {
	id        *krm.DialogflowCXIntentIdentity
	gcpClient *gcp.IntentsClient
	desired   *krm.DialogflowCXIntent
	actual    *cxpb.Intent
}

var _ directbase.Adapter = &IntentAdapter{}

func (a *IntentAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*cxpb.Intent, error) {
	mapCtx := &direct.MapContext{}
	desired := a.desired.DeepCopy()
	resource := DialogflowCXIntentSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	resource.Labels = label.GCPLabels(u)

	return resource, nil
}

func (a *IntentAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Intent", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &cxpb.GetIntentRequest{
		Name: a.id.String(),
	}
	if a.desired != nil && a.desired.Spec.LanguageCode != nil {
		req.LanguageCode = *a.desired.Spec.LanguageCode
	}
	intentpb, err := a.gcpClient.GetIntent(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Intent %q: %w", a.id, err)
	}

	a.actual = intentpb
	return true, nil
}

func (a *IntentAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Intent", "name", a.id)

	u := createOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	req := &cxpb.CreateIntentRequest{
		Parent: a.id.ParentString(),
		Intent: desired,
	}
	if a.desired.Spec.LanguageCode != nil {
		req.LanguageCode = *a.desired.Spec.LanguageCode
	}
	created, err := a.gcpClient.CreateIntent(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Intent %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created Intent", "name", created.GetName())

	parsedID := &krm.DialogflowCXIntentIdentity{}
	if err := parsedID.FromExternal(created.GetName()); err != nil {
		return err
	}
	a.id.Intent = parsedID.Intent

	status := &krm.DialogflowCXIntentStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.Name = direct.LazyPtr(a.id.Intent)
	return createOp.UpdateStatus(ctx, status, nil)
}

func (a *IntentAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Intent", "name", a.id)

	u := updateOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	diff, updateMask, err := common.CompareBrownfieldSpecAndLabels(
		ctx,
		u,
		&a.desired.Spec,
		a.actual,
		"labels",
		DialogflowCXIntentSpec_FromProto,
		DialogflowCXIntentSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if updateMask == nil || len(updateMask.Paths) == 0 {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diff)

		desired.Name = a.id.String()

		req := &cxpb.UpdateIntentRequest{
			UpdateMask: updateMask,
			Intent:     desired,
		}
		if a.desired.Spec.LanguageCode != nil {
			req.LanguageCode = *a.desired.Spec.LanguageCode
		}
		_, err = a.gcpClient.UpdateIntent(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Intent %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Intent", "name", a.id)
	}

	status := &krm.DialogflowCXIntentStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.Name = direct.LazyPtr(a.id.Intent)
	return updateOp.UpdateStatus(ctx, status, nil)
}

func (a *IntentAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowCXIntent{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowCXIntentSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	parent := a.id.ParentString()
	obj.Spec.Parent = &parent
	if a.id.Intent != "" {
		obj.Spec.ResourceID = &a.id.Intent
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DialogflowCXIntentGVK)

	export.SetLabels(u, a.actual.Labels)

	return u, nil
}

func (a *IntentAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Intent", "name", a.id)

	req := &cxpb.DeleteIntentRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteIntent(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent Intent, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Intent %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Intent", "name", a.id)
	return true, nil
}

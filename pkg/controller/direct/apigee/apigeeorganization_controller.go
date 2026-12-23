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

package apigee

import (
	"context"
	"fmt"
	"sort"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigee/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"

	api "google.golang.org/api/apigee/v1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func init() {
	registry.RegisterModel(krm.ApigeeOrganizationGVK, NewApigeeOrganizationModel)
}

func NewApigeeOrganizationModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelApigeeOrganization{config: config}, nil
}

var _ directbase.Model = &modelApigeeOrganization{}

type modelApigeeOrganization struct {
	config *config.ControllerConfig
}

func (m *modelApigeeOrganization) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ApigeeOrganization{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.ApigeeOrganizationIdentity)

	gcpClient, err := newGCPClient(ctx, m.config)
	if err != nil {
		return nil, err
	}
	return &ApigeeOrganizationAdapter{
		id:                  id,
		k8sClient:           reader,
		organizationsClient: gcpClient.organizationsClient(),
		operationsClient:    gcpClient.operationsClient(),
		desired:             obj,
	}, nil
}

func (m *modelApigeeOrganization) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	format := krm.ApigeeOrganizationIdentityFormat
	id, match, err := format.Parse(url)
	if err != nil {
		return nil, err
	}
	if !match {
		return nil, nil
	}
	gcpClient, err := newGCPClient(ctx, m.config)
	if err != nil {
		return nil, err
	}
	return &ApigeeOrganizationAdapter{
		id:                  id,
		organizationsClient: gcpClient.organizationsClient(),
		operationsClient:    gcpClient.operationsClient(),
	}, nil
}

type ApigeeOrganizationAdapter struct {
	id                  *krm.ApigeeOrganizationIdentity
	k8sClient           client.Reader
	organizationsClient *api.OrganizationsService
	operationsClient    *api.OrganizationsOperationsService
	desired             *krm.ApigeeOrganization
	actual              *api.GoogleCloudApigeeV1Organization
}

var _ directbase.Adapter = &ApigeeOrganizationAdapter{}

// Find retrieves the GCP resource.
func (a *ApigeeOrganizationAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)

	// Rule 2: Guard for service-generated ID
	if a.id.ResourceID == "" {
		return false, nil
	}

	log.V(2).Info("getting ApigeeOrganization", "name", a.id.String())
	resource, err := a.organizationsClient.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ApigeeOrganization %q: %w", a.id.String(), err)
	}

	a.actual = resource
	return true, nil
}

// Create creates the resource in GCP based on `spec` and updates status.
func (a *ApigeeOrganizationAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ApigeeOrganization", "id", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()

	// Ensure referenced Project is ready before creating
	if desired.Spec.ProjectRef != nil && desired.Spec.ProjectRef.Name != "" {
		key := types.NamespacedName{
			Namespace: desired.Spec.ProjectRef.Namespace,
			Name:      desired.Spec.ProjectRef.Name,
		}
		if key.Namespace == "" {
			key.Namespace = desired.GetNamespace()
		}
		projectObj := &unstructured.Unstructured{}
		projectObj.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "resourcemanager.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "Project",
		})
		if err := a.k8sClient.Get(ctx, key, projectObj); err != nil {
			if apierrors.IsNotFound(err) {
				return k8s.NewReferenceNotFoundError(projectObj.GroupVersionKind(), key)
			}
			return fmt.Errorf("reading referenced Project %v: %w", key, err)
		}
		if !isObjectReady(projectObj) {
			return k8s.NewReferenceNotReadyError(projectObj.GroupVersionKind(), key)
		}
	}

	projectID, err := refs.ResolveProjectID(ctx, a.k8sClient, desired)
	if err != nil {
		return err
	}

	// Ensure referenced ComputeNetwork is ready before creating
	if desired.Spec.AuthorizedNetworkRef != nil && desired.Spec.AuthorizedNetworkRef.Name != "" {
		key := types.NamespacedName{
			Namespace: desired.Spec.AuthorizedNetworkRef.Namespace,
			Name:      desired.Spec.AuthorizedNetworkRef.Name,
		}
		if key.Namespace == "" {
			key.Namespace = desired.GetNamespace()
		}
		networkObj := &unstructured.Unstructured{}
		networkObj.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "compute.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "ComputeNetwork",
		})
		if err := a.k8sClient.Get(ctx, key, networkObj); err != nil {
			if apierrors.IsNotFound(err) {
				return k8s.NewReferenceNotFoundError(networkObj.GroupVersionKind(), key)
			}
			return fmt.Errorf("reading referenced ComputeNetwork %v: %w", key, err)
		}
		if !isObjectReady(networkObj) {
			return k8s.NewReferenceNotReadyError(networkObj.GroupVersionKind(), key)
		}
	}

	if desired.Spec.AuthorizedNetworkRef != nil {
		if err := desired.Spec.AuthorizedNetworkRef.Normalize(ctx, a.k8sClient, desired.GetNamespace()); err != nil {
			return err
		}
	}
	if desired.Spec.RuntimeDatabaseEncryptionKeyRef != nil {
		if err := desired.Spec.RuntimeDatabaseEncryptionKeyRef.Normalize(ctx, a.k8sClient, desired.GetNamespace()); err != nil {
			return err
		}
	}

	apiObj := ApigeeOrganizationSpec_ToAPI(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	// Rule 3: Do not set identifier on create for service-generated ID resource
	apiObj.Name = ""

	parent := "projects/" + projectID
	op, err := a.organizationsClient.Create(apiObj).Parent(parent).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("creating ApigeeOrganization in %s: %w", parent, err)
	}
	if err := WaitForApigeeOp(ctx, a.operationsClient, op); err != nil {
		return fmt.Errorf("waiting for ApigeeOrganization creation %s: %w", parent, err)
	}

	orgID := projectID
	a.id.ResourceID = orgID
	if err := createOp.SetSpecResourceID(ctx, orgID); err != nil {
		return err
	}

	created, err := a.organizationsClient.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("getting created ApigeeOrganization %s: %w", a.id.String(), err)
	}
	a.actual = created

	status := ApigeeOrganizationStatus_FromAPI(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and updates status.
func (a *ApigeeOrganizationAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ApigeeOrganization", "id", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()

	if desired.Spec.AuthorizedNetworkRef != nil {
		if err := desired.Spec.AuthorizedNetworkRef.Normalize(ctx, a.k8sClient, desired.GetNamespace()); err != nil {
			return err
		}
	}
	if desired.Spec.RuntimeDatabaseEncryptionKeyRef != nil {
		if err := desired.Spec.RuntimeDatabaseEncryptionKeyRef.Normalize(ctx, a.k8sClient, desired.GetNamespace()); err != nil {
			return err
		}
	}

	hasDiff := false
	if direct.ValueOf(desired.Spec.Description) != a.actual.Description {
		hasDiff = true
	}
	if direct.ValueOf(desired.Spec.DisplayName) != a.actual.DisplayName {
		hasDiff = true
	}
	if !propertiesEqual(a.actual.Properties, desired.Spec.Properties) {
		hasDiff = true
	}
	desiredNetwork := ""
	if desired.Spec.AuthorizedNetworkRef != nil {
		desiredNetwork = desired.Spec.AuthorizedNetworkRef.External
	}
	if desiredNetwork != "" && desiredNetwork != a.actual.AuthorizedNetwork {
		hasDiff = true
	}

	if hasDiff {
		if desiredNetwork == "" {
			desiredNetwork = a.actual.AuthorizedNetwork
		}
		updateReq := &api.GoogleCloudApigeeV1Organization{
			Name:              a.id.ResourceID,
			Description:       direct.ValueOf(desired.Spec.Description),
			DisplayName:       direct.ValueOf(desired.Spec.DisplayName),
			AuthorizedNetwork: desiredNetwork,
		}
		if desired.Spec.Properties != nil {
			updateReq.Properties = &api.GoogleCloudApigeeV1Properties{}
			keys := make([]string, 0, len(*desired.Spec.Properties))
			for k := range *desired.Spec.Properties {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				updateReq.Properties.Property = append(updateReq.Properties.Property, &api.GoogleCloudApigeeV1Property{
					Name:  k,
					Value: (*desired.Spec.Properties)[k],
				})
			}
		}

		updated, err := a.organizationsClient.Update(a.id.String(), updateReq).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("updating ApigeeOrganization %s: %w", a.id.String(), err)
		}
		a.actual = updated
	}

	status := ApigeeOrganizationStatus_FromAPI(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Delete deletes the resource from GCP.
func (a *ApigeeOrganizationAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ApigeeOrganization", "name", a.id)

	op, err := a.organizationsClient.Delete(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting ApigeeOrganization %s: %w", a.id.String(), err)
	}

	if err := WaitForApigeeOp(ctx, a.operationsClient, op); err != nil {
		return false, fmt.Errorf("waiting for ApigeeOrganization deletion %s: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted ApigeeOrganization", "name", a.id)
	return true, nil
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ApigeeOrganizationAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called or resource not found")
	}

	mapCtx := &direct.MapContext{}
	spec := ApigeeOrganizationSpec_FromAPI(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj := &krm.ApigeeOrganization{}
	obj.Spec = *spec
	if a.actual.ProjectId != "" {
		obj.Spec.ProjectRef = &refs.ProjectRef{
			External: a.actual.ProjectId,
		}
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.ResourceID)
	u.SetGroupVersionKind(krm.ApigeeOrganizationGVK)
	return u, nil
}

func isObjectReady(u *unstructured.Unstructured) bool {
	conditions, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, c := range conditions {
		cMap, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		if cMap["type"] == "Ready" && cMap["status"] == "True" {
			return true
		}
	}
	return false
}

func propertiesEqual(actual *api.GoogleCloudApigeeV1Properties, desired *map[string]string) bool {
	if actual == nil && (desired == nil || len(*desired) == 0) {
		return true
	}
	if actual == nil || desired == nil {
		return false
	}
	actualMap := make(map[string]string)
	for _, p := range actual.Property {
		if p != nil {
			actualMap[p.Name] = p.Value
		}
	}
	if len(actualMap) != len(*desired) {
		return false
	}
	for k, v := range *desired {
		if actualMap[k] != v {
			return false
		}
	}
	return true
}

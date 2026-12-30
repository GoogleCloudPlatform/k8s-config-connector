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

package apikeys

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	api "cloud.google.com/go/apikeys/apiv2"
	pb "cloud.google.com/go/apikeys/apiv2/apikeyspb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apikeys/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	. "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/mappings" //nolint:revive
)

func init() {
	registry.RegisterModel(krm.APIKeysKeyGVK, newAPIKeysModel)
}

func newAPIKeysModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &model{config: *config}, nil
}

type model struct {
	config config.ControllerConfig
}

// model implements the Model interface.
var _ directbase.Model = &model{}

var keyMapping = NewMapping(&pb.Key{}, &krm.APIKeysKey{},
	Spec("displayName"),
	Spec("restrictions"),
	// Status("uid"),
	Ignore("createTime"),
	Ignore("updateTime"),
	Ignore("deleteTime"),
	Ignore("etag"),
	Ignore("name"),        // TODO: Should be ResourceID?
	Ignore("annotations"), // TODO: Should not ignore
).
	MapNested(&pb.Restrictions{}, &krm.Restrictions{}, "apiTargets",
		"androidKeyRestrictions", "browserKeyRestrictions", "iosKeyRestrictions", "serverKeyRestrictions").
	MapNested(&pb.AndroidKeyRestrictions{}, &krm.AndroidKeyRestrictions{}, "allowedApplications").
	MapNested(&pb.AndroidApplication{}, &krm.AndroidApplication{}, "packageName", "sha1Fingerprint").
	MapNested(&pb.ApiTarget{}, &krm.APITarget{}, "methods", "service").
	MapNested(&pb.BrowserKeyRestrictions{}, &krm.BrowserKeyRestrictions{}, "allowedReferrers").
	MapNested(&pb.IosKeyRestrictions{}, &krm.IosKeyRestrictions{}, "allowedBundleIds").
	MapNested(&pb.ServerKeyRestrictions{}, &krm.ServerKeyRestrictions{}, "allowedIps").
	MustBuild()

type Adapter struct {
	id *krm.APIKeysKeyIdentity

	desired *krm.APIKeysKey
	actual  *krm.APIKeysKey

	gcp *api.Client
}

// Adapter implements the Adapter interface.
var _ directbase.Adapter = &Adapter{}

func (m *model) client(ctx context.Context, project string) (*api.Client, error) {
	opts, err := m.config.RESTClientOptions(config.WithDefaultQuotaProject(project))
	if err != nil {
		return nil, err
	}

	gcpClient, err := api.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building apikeys client: %w", err)
	}
	return gcpClient, err
}

// AdapterForObject implements the Model interface.
func (m *model) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader

	obj := &krm.APIKeysKey{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}

	keyIdentity := id.(*krm.APIKeysKeyIdentity)

	gcp, err := m.client(ctx, keyIdentity.Project)
	if err != nil {
		return nil, err
	}

	return &Adapter{
		id:      keyIdentity,
		desired: obj,
		gcp:     gcp,
	}, nil
}

func (m *model) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	return nil, nil
}

// Find implements the Adapter interface.
func (a *Adapter) Find(ctx context.Context) (bool, error) {
	if a.id.Key == "" {
		return false, nil
	}

	req := &pb.GetKeyRequest{
		Name: a.fullyQualifiedName(),
	}
	key, err := a.gcp.GetKey(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			klog.Warningf("key was not found: %v", err)
			return false, nil
		}
		return false, err
	}

	u := &krm.APIKeysKey{}
	if err := keyMapping.Map(key, u); err != nil {
		return false, err
	}
	a.actual = u

	return true, nil
}

// Delete implements the Adapter interface.
func (a *Adapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	// TODO: Delete via status selfLink?
	req := &pb.DeleteKeyRequest{
		Name: a.fullyQualifiedName(),
	}
	op, err := a.gcp.DeleteKey(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("deleting key: %w", err)
	}

	if _, err := op.Wait(ctx); err != nil {
		return false, fmt.Errorf("waiting for key deletion to complete: %w", err)
	}

	return true, nil
}

// Create implements the Adapter interface.
func (a *Adapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	u := createOp.GetUnstructured()

	log := klog.FromContext(ctx)
	log.V(2).Info("creating object", "u", u)

	req, err := a.buildCreateRequest()
	if err != nil {
		return err
	}

	op, err := a.gcp.CreateKey(ctx, req)
	if err != nil {
		return fmt.Errorf("creating key: %w", err)
	}
	// TODO: Is the resourceID returned if it is dynamically created?  Maybe we should create the UUID?
	created, err := op.Wait(ctx)
	if err != nil {
		if !strings.Contains(err.Error(), "unsupported result type <nil>: <nil>") {
			return fmt.Errorf("waiting for key creation: %w", err)
		}
	} else {
		log.V(2).Info("created key", "key", created)
	}

	status := &krm.APIKeysKeyStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

func (a *Adapter) buildCreateRequest() (*pb.CreateKeyRequest, error) {
	// You can configure only the `display_name`, `restrictions`, and
	// `annotations` fields.
	desired := &pb.Key{}
	if err := keyMapping.Map(a.desired, desired); err != nil {
		return nil, err
	}

	return &pb.CreateKeyRequest{
		Parent: fmt.Sprintf("projects/%s/locations/%s", a.id.Project, a.id.Location),
		KeyId:  a.id.Key,
		Key:    desired,
	}, nil
}

// Update implements the Adapter interface.
func (a *Adapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	// TODO: Where/how do we want to enforce immutability?
	updateMask := &fieldmaskpb.FieldMask{}

	// TODO: I think we can do this with a helper
	if !reflect.DeepEqual(a.desired.Spec.DisplayName, a.actual.Spec.DisplayName) {
		updateMask.Paths = append(updateMask.Paths, "display_name")
	}
	if !reflect.DeepEqual(a.desired.Spec.Restrictions, a.actual.Spec.Restrictions) {
		updateMask.Paths = append(updateMask.Paths, "restrictions")
	}

	// TODO: Annotations
	// if !reflect.DeepEqual(a.desired.Annotations, a.actual.Annotations) {
	// 	updateMask.Paths = append(updateMask.Paths, "annotations")
	// }

	if len(updateMask.Paths) > 0 {
		report := &structuredreporting.Diff{Object: updateOp.GetUnstructured()}
		for _, path := range updateMask.Paths {
			report.AddField(path, nil, nil)
		}
		structuredreporting.ReportDiff(ctx, report)

		key := &pb.Key{}
		if err := keyMapping.Map(a.desired, key); err != nil {
			return err
		}

		req := &pb.UpdateKeyRequest{
			Key:        key,
			UpdateMask: updateMask,
		}

		req.Key.Name = a.fullyQualifiedName()

		op, err := a.gcp.UpdateKey(ctx, req)
		if err != nil {
			return fmt.Errorf("updating key: %w", err)
		}
		if _, err := op.Wait(ctx); err != nil {
			if !strings.Contains(err.Error(), "unsupported result type <nil>: <nil>") {
				return fmt.Errorf("waiting for key update: %w", err)
			}
		}
	}

	status := &krm.APIKeysKeyStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

func (a *Adapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("apikeyskey %q not found", a.fullyQualifiedName())
	}

	spec := direct.LazyPtr(a.actual.Spec)
	specObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(spec)
	if err != nil {
		return nil, fmt.Errorf("error converting apikeyskey spec to unstructured: %w", err)
	}

	u := &unstructured.Unstructured{
		Object: make(map[string]interface{}),
	}
	u.SetName(a.id.Key)
	u.SetGroupVersionKind(krm.APIKeysKeyGVK)
	u.SetLabels(a.actual.Labels)
	if err := unstructured.SetNestedField(u.Object, specObj, "spec"); err != nil {
		return nil, fmt.Errorf("setting spec: %w", err)
	}

	return u, nil
}

func (a *Adapter) fullyQualifiedName() string {
	return fmt.Sprintf("projects/%s/locations/%s/keys/%s", a.id.Project, a.id.Location, a.id.Key)
}

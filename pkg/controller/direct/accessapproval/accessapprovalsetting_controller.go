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
// krm.group: accessapproval.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AccessApprovalSetting

package accessapproval

import (
	"context"
	"fmt"
	"strings"
	"time"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/accessapproval/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/accessapproval/apiv1"
	accessapprovalpb "cloud.google.com/go/accessapproval/apiv1/accessapprovalpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AccessApprovalSettingGVK, NewAccessApprovalSettingsModel)
}

func NewAccessApprovalSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAccessApprovalSettings{config: *config}, nil
}

var _ directbase.Model = &modelAccessApprovalSettings{}

type modelAccessApprovalSettings struct {
	config config.ControllerConfig
}

func (m *modelAccessApprovalSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AccessApprovalSetting{}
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
	id := i.(*krm.AccessApprovalSettingIdentity)

	// Get accessapproval GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AccessApprovalSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAccessApprovalSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//accessapproval.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AccessApprovalSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AccessApprovalSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAccessApprovalSettings) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AccessApprovalSettings client: %w", err)
	}
	return gcpClient, err
}

type AccessApprovalSettingsAdapter struct {
	id        *krm.AccessApprovalSettingIdentity
	gcpClient *gcp.Client
	desired   *krm.AccessApprovalSetting
	actual    *accessapprovalpb.AccessApprovalSettings
}

var _ directbase.Adapter = &AccessApprovalSettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AccessApprovalSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AccessApprovalSettings", "name", a.id)

	req := &accessapprovalpb.GetAccessApprovalSettingsMessage{
		Name: a.id.String(),
	}
	accessapprovalsettingspb, err := a.gcpClient.GetAccessApprovalSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AccessApprovalSettings %q: %w", a.id, err)
	}

	a.actual = accessapprovalsettingspb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AccessApprovalSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AccessApprovalSettings", "name", a.id)

	mapCtx := &direct.MapContext{}
	resource := AccessApprovalSettingSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var updateMask []string
	if len(a.desired.Spec.NotificationEmails) > 0 {
		updateMask = append(updateMask, "notification_emails")
	}
	if len(a.desired.Spec.EnrolledServices) > 0 {
		updateMask = append(updateMask, "enrolled_services")
	}
	if a.desired.Spec.ActiveKeyVersionRef != nil {
		updateMask = append(updateMask, "active_key_version")
	}
	if len(updateMask) == 0 {
		updateMask = append(updateMask, "notification_emails")
	}

	req := &accessapprovalpb.UpdateAccessApprovalSettingsMessage{
		UpdateMask: &fieldmaskpb.FieldMask{Paths: updateMask},
		Settings:   resource,
	}
	created, err := a.gcpClient.UpdateAccessApprovalSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AccessApprovalSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created AccessApprovalSettings", "name", a.id)
	latest, err := a.waitForPropagation(ctx, resource, updateMask)
	if err != nil {
		return err
	}
	if latest != nil {
		created = latest
	}

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AccessApprovalSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AccessApprovalSettings", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AccessApprovalSettingSpec_FromProto,
		AccessApprovalSettingSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
		return a.setStatus(ctx, updateOp, a.actual)
	}

	report.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, report)
	resource.Name = a.id.String()
	req := &accessapprovalpb.UpdateAccessApprovalSettingsMessage{
		UpdateMask: updateMask,
		Settings:   resource,
	}
	updated, err := a.gcpClient.UpdateAccessApprovalSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("updating AccessApprovalSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully updated AccessApprovalSettings", "name", a.id)
	latest, err := a.waitForPropagation(ctx, resource, updateMask.GetPaths())
	if err != nil {
		return err
	}
	if latest != nil {
		updated = latest
	}

	return a.setStatus(ctx, updateOp, updated)
}

func (a *AccessApprovalSettingsAdapter) waitForPropagation(ctx context.Context, desired *accessapprovalpb.AccessApprovalSettings, updateMask []string) (*accessapprovalpb.AccessApprovalSettings, error) {
	log := klog.FromContext(ctx)
	req := &accessapprovalpb.GetAccessApprovalSettingsMessage{
		Name: a.id.String(),
	}
	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout:
			log.V(2).Info("timed out waiting for AccessApprovalSettings propagation, retaining mutation response", "name", a.id)
			return nil, nil
		case <-ticker.C:
			latest, err := a.gcpClient.GetAccessApprovalSettings(ctx, req)
			if err != nil {
				continue
			}
			if isPropagated(desired, latest, updateMask) {
				log.V(2).Info("AccessApprovalSettings propagation complete", "name", a.id)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(15 * time.Second):
				}
				return latest, nil
			}
		}
	}
}

func isPropagated(desired, latest *accessapprovalpb.AccessApprovalSettings, updateMask []string) bool {
	if desired == nil || latest == nil {
		return false
	}
	checkEmails := false
	checkServices := false
	checkKey := false

	if len(updateMask) == 0 {
		checkEmails = true
		checkServices = true
		checkKey = true
	} else {
		for _, mask := range updateMask {
			normalized := strings.ToLower(strings.ReplaceAll(mask, "_", ""))
			switch normalized {
			case "notificationemails":
				checkEmails = true
			case "enrolledservices":
				checkServices = true
			case "activekeyversion":
				checkKey = true
			}
		}
	}

	if checkEmails {
		if !stringSlicesEqual(desired.GetNotificationEmails(), latest.GetNotificationEmails()) {
			return false
		}
	}
	if checkServices {
		if !enrolledServicesEqual(desired.GetEnrolledServices(), latest.GetEnrolledServices()) {
			return false
		}
	}
	if checkKey {
		if desired.GetActiveKeyVersion() != latest.GetActiveKeyVersion() {
			return false
		}
	}

	return true
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, x := range a {
		counts[x]++
	}
	for _, x := range b {
		counts[x]--
		if counts[x] < 0 {
			return false
		}
	}
	return true
}

func enrolledServicesEqual(desired, actual []*accessapprovalpb.EnrolledService) bool {
	if len(desired) != len(actual) {
		return false
	}
	matched := make([]bool, len(actual))
	for _, d := range desired {
		found := false
		for i, a := range actual {
			if matched[i] {
				continue
			}
			if d.GetCloudProduct() == a.GetCloudProduct() {
				if d.GetEnrollmentLevel() == accessapprovalpb.EnrollmentLevel_ENROLLMENT_LEVEL_UNSPECIFIED || d.GetEnrollmentLevel() == a.GetEnrollmentLevel() {
					matched[i] = true
					found = true
					break
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (a *AccessApprovalSettingsAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *accessapprovalpb.AccessApprovalSettings) error {
	status := &krm.AccessApprovalSettingStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	mapCtx := &direct.MapContext{}
	status.ObservedState = AccessApprovalSettingObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AccessApprovalSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AccessApprovalSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AccessApprovalSettingSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	if a.id.Project != "" {
		obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	} else if a.id.Folder != "" {
		obj.Spec.FolderRef = &refsv1beta1.FolderRef{External: a.id.Folder}
	} else if a.id.Organization != "" {
		obj.Spec.OrganizationRef = &refsv1beta1.OrganizationRef{External: a.id.Organization}
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AccessApprovalSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AccessApprovalSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AccessApprovalSettings", "name", a.id)

	// Sleep 6s to ensure previous update cooldown has passed
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-time.After(6 * time.Second):
	}

	req := &accessapprovalpb.DeleteAccessApprovalSettingsMessage{
		Name: a.id.String(),
	}
	var err error
	for i := 0; i < 3; i++ {
		err = a.gcpClient.DeleteAccessApprovalSettings(ctx, req)
		if err == nil {
			break
		}
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent AccessApprovalSettings, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		if strings.Contains(err.Error(), "Precondition check failed") {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(5 * time.Second):
			}
			continue
		}
		return false, fmt.Errorf("deleting AccessApprovalSettings %s: %w", a.id, err)
	}
	if err != nil {
		return false, fmt.Errorf("deleting AccessApprovalSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted AccessApprovalSettings", "name", a.id)
	return true, nil
}

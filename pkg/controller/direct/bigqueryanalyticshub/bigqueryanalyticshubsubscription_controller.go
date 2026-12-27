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
// krm.group: bigqueryanalyticshub.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: BigQueryAnalyticsHubSubscription

package bigqueryanalyticshub

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryanalyticshub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/bigquery/analyticshub/apiv1"
	analyticshubpb "cloud.google.com/go/bigquery/analyticshub/apiv1/analyticshubpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.BigQueryAnalyticsHubSubscriptionGVK, NewSubscriptionModel)
}

func NewSubscriptionModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSubscription{config: *config}, nil
}

var _ directbase.Model = &modelSubscription{}

type modelSubscription struct {
	config config.ControllerConfig
}

func (m *modelSubscription) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BigQueryAnalyticsHubSubscription{}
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
	id := i.(*krm.BigQueryAnalyticsHubSubscriptionIdentity)

	// Get bigqueryanalyticshub GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SubscriptionAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSubscription) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//analyticshub.googleapis.com/") {
		return nil, nil
	}
	id := &krm.BigQueryAnalyticsHubSubscriptionIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SubscriptionAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSubscription) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Subscription client: %w", err)
	}
	return gcpClient, err
}

type SubscriptionAdapter struct {
	id        *krm.BigQueryAnalyticsHubSubscriptionIdentity
	gcpClient *gcp.Client
	desired   *krm.BigQueryAnalyticsHubSubscription
	actual    *analyticshubpb.Subscription
}

var _ directbase.Adapter = &SubscriptionAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SubscriptionAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Subscription", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &analyticshubpb.GetSubscriptionRequest{
		Name: a.id.String(),
	}
	subscriptionpb, err := a.gcpClient.GetSubscription(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Subscription %q: %w", a.id, err)
	}

	a.actual = subscriptionpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SubscriptionAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Subscription", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	destDataset := DestinationDataset_ToProto(mapCtx, desired.Spec.DestinationDataset)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	if desired.Spec.ListingRef != nil && desired.Spec.DataExchangeRef != nil {
		return fmt.Errorf("cannot specify both listingRef and dataExchangeRef")
	}

	var created *analyticshubpb.Subscription
	if desired.Spec.ListingRef != nil {
		listingName := desired.Spec.ListingRef.External
		if listingName == "" {
			return fmt.Errorf("listingRef.external is required")
		}
		req := &analyticshubpb.SubscribeListingRequest{
			Name:        listingName,
			Destination: &analyticshubpb.SubscribeListingRequest_DestinationDataset{DestinationDataset: destDataset},
		}
		resp, err := a.gcpClient.SubscribeListing(ctx, req)
		if err != nil {
			return fmt.Errorf("subscribing to Listing %s: %w", listingName, err)
		}
		created = resp.GetSubscription()
	} else if desired.Spec.DataExchangeRef != nil {
		dataExchangeName := desired.Spec.DataExchangeRef.External
		if dataExchangeName == "" {
			return fmt.Errorf("dataExchangeRef.external is required")
		}
		req := &analyticshubpb.SubscribeDataExchangeRequest{
			Name:               dataExchangeName,
			Destination:        a.id.ParentString(),
			DestinationDataset: destDataset,
			Subscription:       a.id.Subscription,
		}
		op, err := a.gcpClient.SubscribeDataExchange(ctx, req)
		if err != nil {
			return fmt.Errorf("subscribing to DataExchange %s: %w", dataExchangeName, err)
		}
		resp, err := op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("waiting subscribe DataExchange %s: %w", dataExchangeName, err)
		}
		created = resp.GetSubscription()
	} else {
		return fmt.Errorf("exactly one of listingRef or dataExchangeRef must be specified")
	}

	if created == nil {
		return fmt.Errorf("subscription response was empty")
	}

	log.V(2).Info("successfully created Subscription", "name", created.GetName())

	parsedID := &krm.BigQueryAnalyticsHubSubscriptionIdentity{}
	if err := parsedID.FromExternal(created.GetName()); err != nil {
		return err
	}
	a.id.Subscription = parsedID.Subscription

	return a.setStatus(ctx, createOp.UpdateStatus, created)
}

func (a *SubscriptionAdapter) setStatus(ctx context.Context, updateStatus func(context.Context, any, *k8sv1alpha1.Condition) error, subscription *analyticshubpb.Subscription) error {
	status := &krm.BigQueryAnalyticsHubSubscriptionStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = BigQueryAnalyticsHubSubscriptionObservedState_FromProto(mapCtx, subscription)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SubscriptionAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Subscription", "name", a.id)

	if a.desired.Spec.ListingRef != nil && a.desired.Spec.DataExchangeRef != nil {
		return fmt.Errorf("cannot specify both listingRef and dataExchangeRef")
	}

	normalize := func(ctx context.Context, p *analyticshubpb.Subscription) error {
		if ds := p.GetDestinationDataset(); ds != nil && ds.GetLocation() != "" {
			ds.Location = strings.ToLower(ds.GetLocation())
		}
		return nil
	}

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		BigQueryAnalyticsHubSubscriptionSpec_FromProto,
		BigQueryAnalyticsHubSubscriptionSpec_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating BigQueryAnalyticsHubSubscription is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp.UpdateStatus, a.actual)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SubscriptionAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BigQueryAnalyticsHubSubscription{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BigQueryAnalyticsHubSubscriptionSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refs.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.BigQueryAnalyticsHubSubscriptionGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SubscriptionAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Subscription", "name", a.id)

	req := &analyticshubpb.DeleteSubscriptionRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteSubscription(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent Subscription, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Subscription %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Subscription", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Subscription %s: %w", a.id, err)
	}
	return true, nil
}

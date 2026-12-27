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
// krm.group: domains.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DomainsRegistration

package domains

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/api/option"
	"google.golang.org/api/transport/grpc"
	v1pb "google.golang.org/genproto/googleapis/cloud/domains/v1"
	"google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/domains/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.DomainsRegistrationGVK, NewRegistrationModel)
}

func NewRegistrationModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRegistration{config: *config}, nil
}

var _ directbase.Model = &modelRegistration{}

type modelRegistration struct {
	config config.ControllerConfig
}

func (m *modelRegistration) client(ctx context.Context) (v1pb.DomainsClient, longrunningpb.OperationsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, nil, err
	}
	opts = append(opts, option.WithEndpoint("domains.googleapis.com:443"))
	opts = append(opts, option.WithScopes("https://www.googleapis.com/auth/cloud-platform"))

	conn, err := grpc.Dial(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("dialing domains service: %w", err)
	}

	return v1pb.NewDomainsClient(conn), longrunningpb.NewOperationsClient(conn), nil
}

func (m *modelRegistration) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DomainsRegistration{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, err
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DomainsRegistrationIdentity)

	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RegistrationAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
		desired:          obj,
	}, nil
}

func (m *modelRegistration) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//domains.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DomainsRegistrationIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RegistrationAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
	}, nil
}

type RegistrationAdapter struct {
	id               *krm.DomainsRegistrationIdentity
	gcpClient        v1pb.DomainsClient
	operationsClient longrunningpb.OperationsClient
	desired          *krm.DomainsRegistration
	actual           *v1pb.Registration
}

var _ directbase.Adapter = &RegistrationAdapter{}

func (a *RegistrationAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Registration", "name", a.id)

	req := &v1pb.GetRegistrationRequest{
		Name: a.id.String(),
	}
	registrationpb, err := a.gcpClient.GetRegistration(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Registration %q: %w", a.id, err)
	}

	a.actual = registrationpb
	return true, nil
}

func (a *RegistrationAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Registration", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := DomainsRegistrationSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	desired.Name = a.id.String()
	if desired.DomainName == "" {
		desired.DomainName = a.id.Registration
	}

	// Note: RegisterDomainRequest requires a YearlyPrice matching the registry's price
	// for the domain. The Registration proto does not contain a price field in its spec.
	// In real GCP, registering domains incurs financial charges and requires retrieving
	// registration parameters (or domain pricing) beforehand. In this mock-only controller,
	// YearlyPrice is defaulted to 12 USD for simulated domain registrations.
	req := &v1pb.RegisterDomainRequest{
		Parent:       a.id.ParentString(),
		Registration: desired,
		YearlyPrice: &money.Money{
			CurrencyCode: "USD",
			Units:        12,
		},
	}
	op, err := a.gcpClient.RegisterDomain(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Registration %s: %w", a.id, err)
	}

	completedOp, err := a.waitForLRO(ctx, op.GetName())
	if err != nil {
		return fmt.Errorf("waiting create Registration %s: %w", a.id, err)
	}
	if completedOp.GetError() != nil {
		return fmt.Errorf("create Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
	}

	latest, err := a.gcpClient.GetRegistration(ctx, &v1pb.GetRegistrationRequest{Name: a.id.String()})
	if err != nil {
		return fmt.Errorf("getting created Registration %s: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, latest)
}

func (a *RegistrationAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Registration", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DomainsRegistrationSpec_FromProto,
		DomainsRegistrationSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	latest := a.actual
	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		diffRes.MergedDesired.Name = a.id.String()

		var (
			hasManagementChange bool
			hasDNSChange        bool
			hasContactChange    bool
			labelPaths          []string
			managementPaths     []string
			dnsPaths            []string
			contactPaths        []string
		)

		for _, p := range diffRes.FieldMask.GetPaths() {
			switch {
			case p == "labels" || strings.HasPrefix(p, "labels."):
				labelPaths = append(labelPaths, p)
			case p == "management_settings" || strings.HasPrefix(p, "management_settings."):
				hasManagementChange = true
				subPath := strings.TrimPrefix(p, "management_settings.")
				if subPath == "management_settings" {
					managementPaths = append(managementPaths, "transfer_lock_state")
				} else {
					managementPaths = append(managementPaths, subPath)
				}
			case p == "dns_settings" || strings.HasPrefix(p, "dns_settings."):
				hasDNSChange = true
				subPath := strings.TrimPrefix(p, "dns_settings.")
				if subPath == "dns_settings" {
					if a.desired.Spec.DNSSettings != nil {
						if a.desired.Spec.DNSSettings.GoogleDomainsDNS != nil {
							dnsPaths = append(dnsPaths, "google_domains_dns")
						}
						if a.desired.Spec.DNSSettings.CustomDNS != nil {
							dnsPaths = append(dnsPaths, "custom_dns")
						}
						if a.desired.Spec.DNSSettings.GlueRecords != nil {
							dnsPaths = append(dnsPaths, "glue_records")
						}
					}
				} else {
					dnsPaths = append(dnsPaths, subPath)
				}
			case p == "contact_settings" || strings.HasPrefix(p, "contact_settings."):
				hasContactChange = true
				subPath := strings.TrimPrefix(p, "contact_settings.")
				if subPath == "contact_settings" {
					if a.desired.Spec.ContactSettings != nil {
						if a.desired.Spec.ContactSettings.RegistrantContact != nil {
							contactPaths = append(contactPaths, "registrant_contact")
						}
						if a.desired.Spec.ContactSettings.AdminContact != nil {
							contactPaths = append(contactPaths, "admin_contact")
						}
						if a.desired.Spec.ContactSettings.TechnicalContact != nil {
							contactPaths = append(contactPaths, "technical_contact")
						}
						if a.desired.Spec.ContactSettings.Privacy != nil {
							contactPaths = append(contactPaths, "privacy")
						}
					}
				} else {
					contactPaths = append(contactPaths, subPath)
				}
			}
		}

		if hasManagementChange {
			req := &v1pb.ConfigureManagementSettingsRequest{
				Registration:       a.id.String(),
				ManagementSettings: diffRes.MergedDesired.GetManagementSettings(),
				UpdateMask:         &fieldmaskpb.FieldMask{Paths: managementPaths},
			}
			op, err := a.gcpClient.ConfigureManagementSettings(ctx, req)
			if err != nil {
				return fmt.Errorf("configuring management settings for Registration %s: %w", a.id, err)
			}
			completedOp, err := a.waitForLRO(ctx, op.GetName())
			if err != nil {
				return fmt.Errorf("Registration %s waiting configureManagementSettings: %w", a.id, err)
			}
			if completedOp.GetError() != nil {
				return fmt.Errorf("configureManagementSettings Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
			}
		}

		if hasDNSChange {
			req := &v1pb.ConfigureDnsSettingsRequest{
				Registration: a.id.String(),
				DnsSettings:  diffRes.MergedDesired.GetDnsSettings(),
				UpdateMask:   &fieldmaskpb.FieldMask{Paths: dnsPaths},
			}
			op, err := a.gcpClient.ConfigureDnsSettings(ctx, req)
			if err != nil {
				return fmt.Errorf("configuring DNS settings for Registration %s: %w", a.id, err)
			}
			completedOp, err := a.waitForLRO(ctx, op.GetName())
			if err != nil {
				return fmt.Errorf("Registration %s waiting configureDnsSettings: %w", a.id, err)
			}
			if completedOp.GetError() != nil {
				return fmt.Errorf("configureDnsSettings Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
			}
		}

		if hasContactChange {
			req := &v1pb.ConfigureContactSettingsRequest{
				Registration:    a.id.String(),
				ContactSettings: diffRes.MergedDesired.GetContactSettings(),
				UpdateMask:      &fieldmaskpb.FieldMask{Paths: contactPaths},
			}
			if diffRes.MergedDesired.GetContactSettings().GetPrivacy() == v1pb.ContactPrivacy_PUBLIC_CONTACT_DATA {
				req.ContactNotices = []v1pb.ContactNotice{v1pb.ContactNotice_PUBLIC_CONTACT_DATA_ACKNOWLEDGEMENT}
			}
			op, err := a.gcpClient.ConfigureContactSettings(ctx, req)
			if err != nil {
				return fmt.Errorf("configuring contact settings for Registration %s: %w", a.id, err)
			}
			completedOp, err := a.waitForLRO(ctx, op.GetName())
			if err != nil {
				return fmt.Errorf("Registration %s waiting configureContactSettings: %w", a.id, err)
			}
			if completedOp.GetError() != nil {
				return fmt.Errorf("configureContactSettings Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
			}
		}

		if len(labelPaths) > 0 {
			req := &v1pb.UpdateRegistrationRequest{
				UpdateMask:   &fieldmaskpb.FieldMask{Paths: labelPaths},
				Registration: diffRes.MergedDesired,
			}
			op, err := a.gcpClient.UpdateRegistration(ctx, req)
			if err != nil {
				return fmt.Errorf("updating Registration %s: %w", a.id, err)
			}
			completedOp, err := a.waitForLRO(ctx, op.GetName())
			if err != nil {
				return fmt.Errorf("Registration %s waiting update: %w", a.id, err)
			}
			if completedOp.GetError() != nil {
				return fmt.Errorf("update Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
			}
		}

		latest, err = a.gcpClient.GetRegistration(ctx, &v1pb.GetRegistrationRequest{Name: a.id.String()})
		if err != nil {
			return fmt.Errorf("getting updated Registration %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Registration", "name", a.id)
	}

	return a.setStatus(ctx, updateOp, latest)
}

func (a *RegistrationAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DomainsRegistration{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DomainsRegistrationSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refsv1beta1.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Registration)
	u.SetGroupVersionKind(krm.DomainsRegistrationGVK)

	return u, nil
}

func (a *RegistrationAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Registration", "name", a.id)

	req := &v1pb.DeleteRegistrationRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteRegistration(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent Registration, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Registration %s: %w", a.id, err)
	}
	completedOp, err := a.waitForLRO(ctx, op.GetName())
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Registration %s: %w", a.id, err)
	}
	if completedOp.GetError() != nil {
		return false, fmt.Errorf("delete Registration %s failed: %s", a.id, completedOp.GetError().GetMessage())
	}
	log.V(2).Info("successfully deleted Registration", "name", a.id)
	return true, nil
}

func (a *RegistrationAdapter) setStatus(ctx context.Context, op directbase.Operation, registration *v1pb.Registration) error {
	status := &krm.DomainsRegistrationStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DomainsRegistrationObservedState_FromProto(mapCtx, registration)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

func (a *RegistrationAdapter) waitForLRO(ctx context.Context, opName string) (*longrunningpb.Operation, error) {
	pollInterval := 1 * time.Second
	return common.WaitForOperation(ctx, pollInterval, func(op *longrunningpb.Operation) (bool, error) {
		return op.Done, nil
	}, func() (*longrunningpb.Operation, error) {
		return a.operationsClient.GetOperation(ctx, &longrunningpb.GetOperationRequest{Name: opName})
	})
}

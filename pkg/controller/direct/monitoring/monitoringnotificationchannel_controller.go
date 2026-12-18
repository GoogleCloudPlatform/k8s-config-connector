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
	"crypto/sha256"
	"fmt"
	"reflect"
	"sort"
	"strings"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	pb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/monitoring/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/export"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.MonitoringNotificationChannelGVK, newMonitoringNotificationChannelModel)
}

func newMonitoringNotificationChannelModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &monitoringNotificationChannelModel{config: config}, nil
}

type monitoringNotificationChannelModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &monitoringNotificationChannelModel{}

type notificationChannelAdapter struct {
	id      *krm.MonitoringNotificationChannelIdentity
	desired *krm.MonitoringNotificationChannel
	actual  *pb.NotificationChannel
	client  *monitoring.NotificationChannelClient
	reader  client.Reader
}

var _ directbase.Adapter = &notificationChannelAdapter{}

func (m *monitoringNotificationChannelModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	kube := op.Reader

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}

	client, err := gcpClient.newNotificationChannelClient(ctx)
	if err != nil {
		return nil, err
	}

	obj := &krm.MonitoringNotificationChannel{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, kube)
	if err != nil {
		return nil, err
	}

	return &notificationChannelAdapter{
		id:      id.(*krm.MonitoringNotificationChannelIdentity),
		desired: obj,
		client:  client,
		reader:  kube,
	}, nil
}

func (m *monitoringNotificationChannelModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// Format: //monitoring.googleapis.com/projects/PROJECT_ID/notificationChannels/CHANNEL_ID
	if !strings.HasPrefix(url, "//monitoring.googleapis.com/") {
		return nil, nil
	}

	id := &krm.MonitoringNotificationChannelIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}

	if id.NotificationChannel == "" {
		return nil, nil
	}

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}
	client, err := gcpClient.newNotificationChannelClient(ctx)
	if err != nil {
		return nil, err
	}
	return &notificationChannelAdapter{
		id:     id,
		client: client,
	}, nil
}

func (a *notificationChannelAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)

	// Rule 2: Guard for service-generated ID
	if a.id.NotificationChannel == "" {
		return false, nil
	}

	req := &pb.GetNotificationChannelRequest{
		Name: a.id.FullyQualifiedName(),
	}
	found, err := a.client.GetNotificationChannel(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}

	log.V(2).Info("found NotificationChannel", "name", found.GetName())
	a.actual = found
	return true, nil
}

func (a *notificationChannelAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	u := createOp.GetUnstructured()

	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	// Rule 3: Never set desired.Name for service-generated ID resource
	desired.Name = ""

	req := &pb.CreateNotificationChannelRequest{
		Name:                a.id.Parent(),
		NotificationChannel: desired,
	}

	log.V(2).Info("creating NotificationChannel", "parent", req.GetName())
	created, err := a.client.CreateNotificationChannel(ctx, req)
	if err != nil {
		return err
	}
	log.V(2).Info("created NotificationChannel", "name", created.GetName())
	a.actual = created

	tokens := strings.Split(created.GetName(), "/")
	channelID := tokens[len(tokens)-1]
	a.id.NotificationChannel = channelID

	if err := createOp.SetSpecResourceID(ctx, channelID); err != nil {
		return err
	}

	if err := createOp.SetMBUR(ctx, a.computeMBUR(ctx)); err != nil {
		return err
	}

	return a.updateStatus(ctx, createOp, a.actual)
}

func (a *notificationChannelAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	u := updateOp.GetUnstructured()

	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	sensitiveLabelsMatch, err := updateOp.CompareMBUR(a.computeMBUR(ctx))
	if err != nil {
		return err
	}
	if !sensitiveLabelsMatch && a.desired.Spec.SensitiveLabels != nil {
		// During direct takeover from the legacy controller, the resource does not yet have
		// the mutable-but-unreadable-fields-hash annotation, but may have the legacy
		// mutable-but-unreadable-fields annotation. If so, verify whether the spec matches
		// the legacy annotation to avoid spurious update during initial direct adoption.
		annotations := u.GetAnnotations()
		if _, hasHash := annotations[k8s.MutableButUnreadableFieldsHashAnnotation]; !hasHash {
			if legacyMBUR, hasLegacy := annotations[k8s.MutableButUnreadableFieldsAnnotation]; hasLegacy && legacyMBUR != "" {
				k8sResource, err := k8s.NewResource(u)
				if err == nil {
					savedMBUR, err := k8s.GetMutableButUnreadableFieldsFromAnnotations(k8sResource, [][]string{{"sensitiveLabels"}})
					if err == nil {
						currentMBUR, err := k8s.GenerateMutableButUnreadableFieldsState(k8sResource, [][]string{{"sensitiveLabels"}})
						if err == nil && reflect.DeepEqual(savedMBUR, currentMBUR) {
							sensitiveLabelsMatch = true
						}
					}
				}
			}
		}
	}

	normalize := func(ctx context.Context, p *pb.NotificationChannel) error {
		if p.Labels != nil && sensitiveLabelsMatch {
			if a.desired.Spec.SensitiveLabels != nil {
				if a.desired.Spec.SensitiveLabels.Password != nil {
					delete(p.Labels, "password")
				}
				if a.desired.Spec.SensitiveLabels.AuthToken != nil {
					delete(p.Labels, "auth_token")
				}
				if a.desired.Spec.SensitiveLabels.ServiceKey != nil {
					delete(p.Labels, "service_key")
				}
			}
		}
		return nil
	}

	diff, updateMask, err := common.CompareBrownfieldSpecAndLabels(
		ctx,
		u,
		&a.desired.Spec,
		a.actual,
		"user_labels",
		MonitoringNotificationChannelSpec_FromProto,
		MonitoringNotificationChannelSpec_ToProto,
		normalize,
	)
	if err != nil {
		return fmt.Errorf("comparing %s: %w", a.id.FullyQualifiedName(), err)
	}

	// If sensitive labels changed, ensure "labels" is added to updateMask
	if !sensitiveLabelsMatch && a.desired.Spec.SensitiveLabels != nil {
		if updateMask == nil {
			updateMask = &fieldmaskpb.FieldMask{}
		}
		hasLabelsPath := false
		for _, p := range updateMask.Paths {
			if p == "labels" {
				hasLabelsPath = true
				break
			}
		}
		if !hasLabelsPath {
			updateMask.Paths = append(updateMask.Paths, "labels")
			if diff == nil {
				diff = &structuredreporting.Diff{}
			}
			diff.AddField("labels", a.actual.Labels, desired.Labels)
		}
	}

	if updateMask != nil && len(updateMask.Paths) > 0 {
		sort.Strings(updateMask.Paths)
		diff.Object = u
		structuredreporting.ReportDiff(ctx, diff)

		desired.Name = a.id.FullyQualifiedName()
		req := &pb.UpdateNotificationChannelRequest{
			NotificationChannel: desired,
			UpdateMask:          updateMask,
		}
		log.V(2).Info("updating NotificationChannel", "name", req.GetNotificationChannel().GetName(), "updateMask", req.GetUpdateMask())
		updated, err := a.client.UpdateNotificationChannel(ctx, req)
		if err != nil {
			return err
		}
		log.V(2).Info("updated NotificationChannel", "name", updated.GetName())
		a.actual = updated
	}

	if err := updateOp.SetMBUR(ctx, a.computeMBUR(ctx)); err != nil {
		return err
	}

	return a.updateStatus(ctx, updateOp, a.actual)
}

func (a *notificationChannelAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)

	if a.id.NotificationChannel == "" {
		return true, nil
	}

	var force bool
	if a.desired != nil {
		force = direct.ValueOf(a.desired.Spec.ForceDelete)
	}

	req := &pb.DeleteNotificationChannelRequest{
		Name:  a.id.FullyQualifiedName(),
		Force: force,
	}

	log.V(2).Info("deleting NotificationChannel", "name", req.GetName())
	err := a.client.DeleteNotificationChannel(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, err
	}
	return true, nil
}

func (a *notificationChannelAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() need to be called before Export()")
	}

	u := &unstructured.Unstructured{}

	obj := &krm.MonitoringNotificationChannel{}
	mc := &direct.MapContext{}
	obj.Spec = *MonitoringNotificationChannelSpec_FromProto(mc, a.actual)
	if err := mc.Err(); err != nil {
		return nil, fmt.Errorf("error converting NotificationChannel from API: %w", err)
	}

	obj.Spec.ResourceID = direct.LazyPtr(a.id.NotificationChannel)

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	if a.actual.DisplayName != "" {
		u.SetName(a.actual.DisplayName)
	} else {
		u.SetName(a.id.NotificationChannel)
	}
	u.SetGroupVersionKind(krm.MonitoringNotificationChannelGVK)

	export.SetProjectID(u, a.id.Project)
	export.SetLabels(u, a.actual.UserLabels)

	return u, nil
}

func (a *notificationChannelAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*pb.NotificationChannel, error) {
	if a.desired == nil {
		return nil, fmt.Errorf("desired KRM object is nil")
	}

	if a.reader != nil {
		if err := common.NormalizeReferences(ctx, a.reader, a.desired, nil); err != nil {
			return nil, fmt.Errorf("normalizing references: %w", err)
		}
	}

	mapCtx := &direct.MapContext{}
	desired := MonitoringNotificationChannelSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	// metadata.name -> displayName
	desired.DisplayName = a.desired.GetName()

	// metadata.labels -> userLabels
	if u != nil {
		desired.UserLabels = label.GCPLabels(u)
	} else if a.desired != nil {
		desired.UserLabels = label.NewGCPLabelsFromK8sLabels(a.desired.GetLabels())
	}

	// Resolve and merge spec.sensitiveLabels into labels
	sensitiveLabels, err := a.resolveSensitiveLabels(ctx)
	if err != nil {
		return nil, err
	}
	if len(sensitiveLabels) > 0 {
		if desired.Labels == nil {
			desired.Labels = make(map[string]string)
		} else {
			cloned := make(map[string]string, len(desired.Labels)+len(sensitiveLabels))
			for k, v := range desired.Labels {
				cloned[k] = v
			}
			desired.Labels = cloned
		}
		for k, v := range sensitiveLabels {
			if _, exists := a.desired.Spec.Labels[k]; exists {
				return nil, fmt.Errorf("sensitive label %q cannot be configured in both spec.labels and spec.sensitiveLabels", k)
			}
			desired.Labels[k] = v
		}
	}

	return desired, nil
}

func (a *notificationChannelAdapter) resolveSensitiveLabels(ctx context.Context) (map[string]string, error) {
	if a.desired == nil || a.desired.Spec.SensitiveLabels == nil {
		return nil, nil
	}
	if a.reader == nil {
		return nil, nil
	}
	out := make(map[string]string)
	ns := a.desired.GetNamespace()
	sl := a.desired.Spec.SensitiveLabels
	if sl.AuthToken != nil {
		val, err := sl.AuthToken.ReadSecretValue(ctx, "spec.sensitiveLabels.authToken", ns, a.reader)
		if err != nil {
			return nil, err
		}
		if val != nil {
			out["auth_token"] = *val
		}
	}
	if sl.Password != nil {
		val, err := sl.Password.ReadSecretValue(ctx, "spec.sensitiveLabels.password", ns, a.reader)
		if err != nil {
			return nil, err
		}
		if val != nil {
			out["password"] = *val
		}
	}
	if sl.ServiceKey != nil {
		val, err := sl.ServiceKey.ReadSecretValue(ctx, "spec.sensitiveLabels.serviceKey", ns, a.reader)
		if err != nil {
			return nil, err
		}
		if val != nil {
			out["service_key"] = *val
		}
	}
	return out, nil
}

func (a *notificationChannelAdapter) computeMBUR(ctx context.Context) func() (string, error) {
	return func() (string, error) {
		if a.desired == nil || a.desired.Spec.SensitiveLabels == nil {
			return "", nil
		}
		sensitive, err := a.resolveSensitiveLabels(ctx)
		if err != nil {
			return "", err
		}
		if len(sensitive) == 0 {
			return "", nil
		}
		keys := make([]string, 0, len(sensitive))
		for k := range sensitive {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		h := sha256.New()
		for _, k := range keys {
			h.Write([]byte(k))
			h.Write([]byte(":"))
			h.Write([]byte(sensitive[k]))
			h.Write([]byte(";"))
		}
		return fmt.Sprintf("%x", h.Sum(nil)), nil
	}
}

func (a *notificationChannelAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.NotificationChannel) error {
	mapCtx := &direct.MapContext{}
	status := MonitoringNotificationChannelStatus_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ObservedGeneration = direct.LazyPtr(a.desired.GetGeneration())
	return op.UpdateStatus(ctx, status, nil)
}

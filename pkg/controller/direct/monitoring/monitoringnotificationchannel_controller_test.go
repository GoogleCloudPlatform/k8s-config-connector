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
	"testing"

	pb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/monitoring/v1beta1"
	refsv1beta1secret "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1/secret"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestNotificationChannel_ResolveSensitiveLabelsAndMBUR(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-secret",
			Namespace: "test-ns",
		},
		Data: map[string][]byte{
			"password": []byte("my-secret-pass"),
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()

	adapter := &notificationChannelAdapter{
		reader: fakeClient,
		desired: &krm.MonitoringNotificationChannel{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "channel-1",
				Namespace: "test-ns",
			},
			Spec: krm.MonitoringNotificationChannelSpec{
				SensitiveLabels: &krm.SensitiveLabels{
					Password: &refsv1beta1secret.Legacy{
						ValueFrom: &refsv1beta1secret.LegacyValueFrom{
							SecretKeyRef: &refsv1beta1secret.LegacyValueFromSecretKeyRef{
								Name: "test-secret",
								Key:  "password",
							},
						},
					},
				},
			},
		},
	}

	sensitive, err := adapter.resolveSensitiveLabels(ctx)
	if err != nil {
		t.Fatalf("resolveSensitiveLabels() failed: %v", err)
	}
	if sensitive["password"] != "my-secret-pass" {
		t.Errorf("expected password=%q, got %q", "my-secret-pass", sensitive["password"])
	}

	computeHash := adapter.computeMBUR(ctx)
	hash1, err := computeHash()
	if err != nil {
		t.Fatalf("computeMBUR() failed: %v", err)
	}
	if hash1 == "" {
		t.Fatal("expected non-empty MBUR hash")
	}

	hash2, err := computeHash()
	if err != nil {
		t.Fatalf("second computeMBUR() failed: %v", err)
	}
	if hash1 != hash2 {
		t.Errorf("expected deterministic hash: got %q vs %q", hash1, hash2)
	}

	// Update secret and verify hash changes
	secret.Data["password"] = []byte("new-pass")
	if err := fakeClient.Update(ctx, secret); err != nil {
		t.Fatalf("failed to update secret: %v", err)
	}

	hash3, err := computeHash()
	if err != nil {
		t.Fatalf("third computeMBUR() failed: %v", err)
	}
	if hash1 == hash3 {
		t.Errorf("expected hash to change when secret changes, but both are %q", hash1)
	}
}

func TestNotificationChannel_BuildDesired_ConflictError(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-secret",
			Namespace: "test-ns",
		},
		Data: map[string][]byte{
			"password": []byte("my-secret-pass"),
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()

	adapter := &notificationChannelAdapter{
		reader: fakeClient,
		desired: &krm.MonitoringNotificationChannel{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "channel-1",
				Namespace: "test-ns",
			},
			Spec: krm.MonitoringNotificationChannelSpec{
				Labels: map[string]string{
					"password": "plain-password",
				},
				SensitiveLabels: &krm.SensitiveLabels{
					Password: &refsv1beta1secret.Legacy{
						ValueFrom: &refsv1beta1secret.LegacyValueFrom{
							SecretKeyRef: &refsv1beta1secret.LegacyValueFromSecretKeyRef{
								Name: "test-secret",
								Key:  "password",
							},
						},
					},
				},
			},
		},
	}

	_, err := adapter.buildDesired(ctx, nil)
	if err == nil {
		t.Fatal("expected error when sensitive label is configured in both labels and sensitiveLabels, got nil")
	}
}

func TestNotificationChannel_OutputOnlyFieldsMasking(t *testing.T) {
	// Verify that output-only fields like MutationRecords on pb.NotificationChannel do not cause mapping panics
	actual := &pb.NotificationChannel{
		Name:        "projects/test-project/notificationChannels/123",
		DisplayName: "my-channel",
		Type:        "email",
		CreationRecord: &pb.MutationRecord{
			MutateTime: nil,
			MutatedBy:  "user@example.com",
		},
		MutationRecords: []*pb.MutationRecord{
			{MutatedBy: "user@example.com"},
		},
	}

	mapCtx := &direct.MapContext{}
	status := MonitoringNotificationChannelStatus_FromProto(mapCtx, actual)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("MonitoringNotificationChannelStatus_FromProto() failed: %v", err)
	}
	if status == nil || status.Name == nil || *status.Name != actual.Name {
		t.Errorf("expected status.name=%q, got %+v", actual.Name, status)
	}
}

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

package v1beta1

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestMonitoringNotificationChannelIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *MonitoringNotificationChannelIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/notificationChannels/my-channel",
			want: &MonitoringNotificationChannelIdentity{
				Project:             "my-project",
				NotificationChannel: "my-channel",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://monitoring.googleapis.com/projects/my-project/notificationChannels/my-channel",
			want: &MonitoringNotificationChannelIdentity{
				Project:             "my-project",
				NotificationChannel: "my-channel",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &MonitoringNotificationChannelIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestMonitoringNotificationChannel_GetIdentity(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	tests := []struct {
		name    string
		obj     *MonitoringNotificationChannel
		wantErr bool
		want    *MonitoringNotificationChannelIdentity
	}{
		{
			name: "unset resourceID without status.name",
			obj: &MonitoringNotificationChannel{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "test-project",
					},
				},
			},
			want: &MonitoringNotificationChannelIdentity{
				Project:             "test-project",
				NotificationChannel: "",
			},
		},
		{
			name: "unset resourceID with status.name adopts server-assigned ID",
			obj: &MonitoringNotificationChannel{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "test-project",
					},
				},
				Status: MonitoringNotificationChannelStatus{
					Name: strPtr("projects/test-project/notificationChannels/server-channel-123"),
				},
			},
			want: &MonitoringNotificationChannelIdentity{
				Project:             "test-project",
				NotificationChannel: "server-channel-123",
			},
		},
		{
			name: "explicit resourceID matches status.name",
			obj: &MonitoringNotificationChannel{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "test-project",
					},
				},
				Spec: MonitoringNotificationChannelSpec{
					ResourceID: strPtr("server-channel-123"),
				},
				Status: MonitoringNotificationChannelStatus{
					Name: strPtr("projects/test-project/notificationChannels/server-channel-123"),
				},
			},
			want: &MonitoringNotificationChannelIdentity{
				Project:             "test-project",
				NotificationChannel: "server-channel-123",
			},
		},
		{
			name: "explicit resourceID does not match status.name error",
			obj: &MonitoringNotificationChannel{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "test-project",
					},
				},
				Spec: MonitoringNotificationChannelSpec{
					ResourceID: strPtr("channel-abc"),
				},
				Status: MonitoringNotificationChannelStatus{
					Name: strPtr("projects/test-project/notificationChannels/channel-xyz"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := tt.obj.GetIdentity(t.Context(), nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				got := id.(*MonitoringNotificationChannelIdentity)
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

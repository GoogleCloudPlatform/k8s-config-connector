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

// +tool:controller-client
// proto.service: google.monitoring.dashboard.v1.DashboardsService

package monitoring

import (
	"context"
	"fmt"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	api "google.golang.org/api/monitoring/v1"
)

type gcpClient struct {
	config config.ControllerConfig
}

func newGCPClient(config *config.ControllerConfig) (*gcpClient, error) {
	gcpClient := &gcpClient{
		config: *config,
	}
	return gcpClient, nil
}

func (m *gcpClient) newDashboardsService(ctx context.Context) (*api.ProjectsDashboardsService, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	service, err := api.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building dashboard service: %w", err)
	}
	return service.Projects.Dashboards, nil
}

func (m *gcpClient) newAlertPolicyClient(ctx context.Context) (*monitoring.AlertPolicyClient, error) {
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	client, err := monitoring.NewAlertPolicyClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building alert policy client: %w", err)
	}
	return client, err
}

func (m *gcpClient) newNotificationChannelClient(ctx context.Context) (*monitoring.NotificationChannelClient, error) {
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	client, err := monitoring.NewNotificationChannelClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building notification channel client: %w", err)
	}
	return client, err
}

func (m *gcpClient) newServiceMonitoringClient(ctx context.Context) (*monitoring.ServiceMonitoringClient, error) {
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	client, err := monitoring.NewServiceMonitoringClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building service monitoring client: %w", err)
	}
	return client, err
}

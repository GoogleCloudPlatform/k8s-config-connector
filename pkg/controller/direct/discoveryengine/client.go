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

package discoveryengine

import (
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"google.golang.org/api/option"
)

// EndpointForLocation returns the DiscoveryEngine regional endpoint for a given location.
// For "global" or empty location, the default endpoint is used (represented by empty string).
// Non-global locations (such as "us" and "eu") use locational endpoints (e.g.
// "https://us-discoveryengine.googleapis.com" or "https://eu-discoveryengine.googleapis.com")
// rather than REP endpoints ("https://discoveryengine.<location>.rep.googleapis.com") so that:
//  1. Clusters using standard Private Google Access (PGA) without PSC-REP can resolve and route traffic natively.
//  2. The "eu" multi-region works cleanly, as discoveryengine.eu.rep.googleapis.com is not yet GA/published for general use,
//     whereas https://eu-discoveryengine.googleapis.com is GA.
//
// Note: GCP and MockGCP accept both locational and REP endpoints (e.g., discoveryengine.us.rep.googleapis.com),
// but KCC targets locational endpoints for universal compatibility across PGA and public environments.
func EndpointForLocation(location string) string {
	if location != "" && location != "global" {
		return fmt.Sprintf("https://%s-discoveryengine.googleapis.com", location)
	}
	return ""
}

func restClientOptions(cfg config.ControllerConfig, projectID, location string) ([]option.ClientOption, error) {
	if !cfg.UserProjectOverride || cfg.BillingProject == "" {
		cfg.UserProjectOverride = true
		cfg.BillingProject = projectID
	}

	opts, err := cfg.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	if endpoint := EndpointForLocation(location); endpoint != "" {
		opts = append(opts, option.WithEndpoint(endpoint))
	}

	return opts, nil
}

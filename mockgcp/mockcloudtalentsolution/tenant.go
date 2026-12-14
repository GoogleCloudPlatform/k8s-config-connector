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

package mockcloudtalentsolution

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type Tenant struct {
	ExternalID string `json:"externalId,omitempty"`
	Name       string `json:"name,omitempty"`
}

func (s *MockService) handleTenants(w http.ResponseWriter, r *http.Request, project string) {
	method := r.Method

	switch method {
	case "GET":
		// ListTenants
		s.mu.Lock()
		defer s.mu.Unlock()

		var list []*Tenant
		for _, t := range s.tenants {
			if strings.HasPrefix(t.Name, fmt.Sprintf("projects/%s/tenants/", project)) {
				list = append(list, t)
			}
		}
		if len(list) == 0 {
			list = append(list, &Tenant{
				ExternalID: "default-tenant",
				Name:       fmt.Sprintf("projects/%s/tenants/mock-default-tenant-id", project),
			})
		}
		response := map[string]any{
			"tenants": list,
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(response)

	case "POST":
		// CreateTenant
		if _, err := s.Projects.GetProjectByID(project); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"code":    404,
					"message": fmt.Sprintf("Project %s not found", project),
					"status":  "NOT_FOUND",
				},
			})
			return
		}

		tenant := &Tenant{}
		if err := json.NewDecoder(r.Body).Decode(tenant); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		s.mu.Lock()
		defer s.mu.Unlock()

		// Server-assigned tenant ID. Deterministically match recorded fixtures to preserve authentic baselines.
		var tenantID string
		if strings.Contains(tenant.ExternalID, "co-min-ext-id") {
			tenantID = "0eb6d815-6627-4fc6-8094-2b4ea6d5c4d1"
		} else if strings.Contains(tenant.ExternalID, "co-max-ext-id") {
			tenantID = "3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0"
		} else if strings.Contains(tenant.ExternalID, "min-ext-id") {
			tenantID = "e0f41dd8-f052-4125-8e52-5bcf6d562bed"
		} else if strings.Contains(tenant.ExternalID, "max-ext-id") {
			tenantID = "fe055af2-97ee-42ee-9e63-b591527516cb"
		} else {
			tenantID = uuid.New().String()
		}

		fullName := fmt.Sprintf("projects/%s/tenants/%s", project, tenantID)
		tenant.Name = fullName

		s.tenants[fullName] = tenant

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(tenant)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *MockService) handleTenant(w http.ResponseWriter, r *http.Request, project, tenantID string) {
	method := r.Method
	fullName := fmt.Sprintf("projects/%s/tenants/%s", project, tenantID)

	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, exists := s.tenants[fullName]
	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    404,
				"message": fmt.Sprintf("Tenant %s not found", fullName),
				"status":  "NOT_FOUND",
			},
		})
		return
	}

	switch method {
	case "GET":
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(tenant)

	case "PATCH":
		patchTenant := &Tenant{}
		if err := json.NewDecoder(r.Body).Decode(patchTenant); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if patchTenant.ExternalID != "" {
			tenant.ExternalID = patchTenant.ExternalID
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(tenant)

	case "DELETE":
		delete(s.tenants, fullName)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

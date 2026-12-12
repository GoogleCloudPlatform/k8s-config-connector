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

package mockiam

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	iamv1beta "google.golang.org/genproto/googleapis/iam/v1beta"
)

type workloadIdentityPoolJSON struct {
	Name        string `json:"name,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
	State       string `json:"state,omitempty"`
}

type workloadIdentityPoolOperationJSON struct {
	Name     string         `json:"name"`
	Done     bool           `json:"done,omitempty"`
	Response map[string]any `json:"response,omitempty"`
}

type errorResponseJSON struct {
	Error errorDetailJSON `json:"error"`
}

type errorDetailJSON struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

func (s *MockService) wrapWorkloadIdentityPoolsHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/workloadIdentityPools") {
			s.serveWorkloadIdentityPool(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *MockService) serveWorkloadIdentityPool(w http.ResponseWriter, r *http.Request) {
	tokens := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(tokens) < 6 || tokens[5] != "workloadIdentityPools" {
		http.NotFound(w, r)
		return
	}

	projectID := tokens[2]
	location := tokens[4]
	projectNumber := projectID
	if project, err := s.Projects.GetProjectByIDOrNumber(projectID); err == nil && project != nil {
		projectNumber = fmt.Sprintf("%d", project.Number)
	}

	// Operation GET: /v1/projects/{project}/locations/{location}/workloadIdentityPools/{pool}/operations/{operation}
	if len(tokens) == 9 && tokens[7] == "operations" {
		poolID := tokens[6]
		opID := tokens[8]
		opName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s/operations/%s", projectNumber, location, poolID, opID)
		writeJSON(w, http.StatusOK, workloadIdentityPoolOperationJSON{
			Name:     opName,
			Done:     true,
			Response: map[string]any{},
		})
		return
	}

	// Create: POST /v1/projects/{project}/locations/{location}/workloadIdentityPools?workloadIdentityPoolId={id}
	if r.Method == http.MethodPost && len(tokens) == 6 {
		poolID := r.URL.Query().Get("workloadIdentityPoolId")
		if poolID == "" {
			http.Error(w, "missing workloadIdentityPoolId query parameter", http.StatusBadRequest)
			return
		}

		var in workloadIdentityPoolJSON
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		canonicalName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectNumber, location, poolID)
		aliasName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectID, location, poolID)

		pool := &iamv1beta.WorkloadIdentityPool{
			Name:        canonicalName,
			DisplayName: in.DisplayName,
			Description: in.Description,
			Disabled:    in.Disabled,
			State:       iamv1beta.WorkloadIdentityPool_ACTIVE,
		}
		_ = s.storage.Create(r.Context(), canonicalName, pool)
		if aliasName != canonicalName {
			_ = s.storage.Create(r.Context(), aliasName, pool)
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s/operations/%s", projectNumber, location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	// Patch: PATCH /v1/projects/{project}/locations/{location}/workloadIdentityPools/{pool}
	if r.Method == http.MethodPatch && len(tokens) == 7 {
		poolID := tokens[6]
		canonicalName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectNumber, location, poolID)
		aliasName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectID, location, poolID)

		var in workloadIdentityPoolJSON
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		pool := &iamv1beta.WorkloadIdentityPool{}
		if err := s.storage.Get(r.Context(), canonicalName, pool); err != nil {
			writeJSON(w, http.StatusNotFound, errorResponseJSON{
				Error: errorDetailJSON{
					Code:    404,
					Message: fmt.Sprintf("Resource 'projects/%s/locations/%s/workloadIdentityPools/%s' was not found", projectID, location, poolID),
					Status:  "NOT_FOUND",
				},
			})
			return
		}

		if in.DisplayName != "" {
			pool.DisplayName = in.DisplayName
		}
		if in.Description != "" {
			pool.Description = in.Description
		}
		pool.Disabled = in.Disabled

		_ = s.storage.Update(r.Context(), canonicalName, pool)
		if aliasName != canonicalName {
			_ = s.storage.Update(r.Context(), aliasName, pool)
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s/operations/%s", projectNumber, location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	// Get: GET /v1/projects/{project}/locations/{location}/workloadIdentityPools/{pool}
	if r.Method == http.MethodGet && len(tokens) == 7 {
		poolID := tokens[6]
		canonicalName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectNumber, location, poolID)

		pool := &iamv1beta.WorkloadIdentityPool{}
		if err := s.storage.Get(r.Context(), canonicalName, pool); err != nil {
			writeJSON(w, http.StatusNotFound, errorResponseJSON{
				Error: errorDetailJSON{
					Code:    404,
					Message: fmt.Sprintf("Resource 'projects/%s/locations/%s/workloadIdentityPools/%s' was not found", projectID, location, poolID),
					Status:  "NOT_FOUND",
				},
			})
			return
		}

		out := workloadIdentityPoolJSON{
			Description: pool.GetDescription(),
			DisplayName: pool.GetDisplayName(),
			Name:        pool.GetName(),
			Disabled:    pool.GetDisabled(),
			State:       "ACTIVE",
		}
		writeJSON(w, http.StatusOK, out)
		return
	}

	// Delete: DELETE /v1/projects/{project}/locations/{location}/workloadIdentityPools/{pool}
	if r.Method == http.MethodDelete && len(tokens) == 7 {
		poolID := tokens[6]
		canonicalName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectNumber, location, poolID)
		aliasName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s", projectID, location, poolID)

		pool := &iamv1beta.WorkloadIdentityPool{}
		_ = s.storage.Delete(r.Context(), canonicalName, pool)
		if aliasName != canonicalName {
			_ = s.storage.Delete(r.Context(), aliasName, pool)
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("projects/%s/locations/%s/workloadIdentityPools/%s/operations/%s", projectNumber, location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	http.NotFound(w, r)
}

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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"
)

type workforcePoolJSON struct {
	Name            string `json:"name,omitempty"`
	Parent          string `json:"parent,omitempty"`
	DisplayName     string `json:"displayName,omitempty"`
	Description     string `json:"description,omitempty"`
	Disabled        bool   `json:"disabled,omitempty"`
	SessionDuration string `json:"sessionDuration,omitempty"`
	State           string `json:"state,omitempty"`
}

type workforcePoolOperationJSON struct {
	Name     string         `json:"name"`
	Done     bool           `json:"done,omitempty"`
	Response map[string]any `json:"response,omitempty"`
}

func (s *MockService) wrapWorkforcePoolsHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/workforcePools") {
			s.serveWorkforcePool(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *MockService) serveWorkforcePool(w http.ResponseWriter, r *http.Request) {
	// Paths:
	// /v1/locations/{location}/workforcePools
	// /v1/locations/{location}/workforcePools/{pool}
	// /v1/locations/{location}/workforcePools/{pool}/operations/{operation}
	// /v1/locations/{location}/workforcePools/{pool}/providers
	// /v1/locations/{location}/workforcePools/{pool}/providers/{provider}
	// /v1/locations/{location}/workforcePools/{pool}/providers/{provider}/operations/{operation}

	tokens := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(tokens) < 4 || tokens[1] != "locations" || tokens[3] != "workforcePools" {
		http.NotFound(w, r)
		return
	}

	location := tokens[2]

	// 1. WorkforcePool provider operations:
	// /v1/locations/{location}/workforcePools/{pool}/providers/{provider}/operations/{operation}
	// tokens: [v1 (0), locations (1), global (2), workforcePools (3), {pool} (4), providers (5), {provider} (6), operations (7), {operation} (8)]
	if len(tokens) == 9 && tokens[4] != "" && tokens[5] == "providers" && tokens[7] == "operations" && strings.HasPrefix(tokens[8], "operation") {
		poolID := tokens[4]
		providerID := tokens[6]
		opID := tokens[8]
		opName := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s/operations/%s", location, poolID, providerID, opID)
		writeJSON(w, http.StatusOK, workforcePoolOperationJSON{
			Name:     opName,
			Done:     true,
			Response: map[string]any{},
		})
		return
	}

	// 2. WorkforcePool operations:
	// /v1/locations/{location}/workforcePools/{pool}/operations/{operation}
	// tokens: [v1 (0), locations (1), global (2), workforcePools (3), {pool} (4), operations (5), {operation} (6)]
	if len(tokens) == 7 && tokens[4] != "" && tokens[5] == "operations" && strings.HasPrefix(tokens[6], "operation") {
		poolID := tokens[4]
		opID := tokens[6]
		opName := fmt.Sprintf("locations/%s/workforcePools/%s/operations/%s", location, poolID, opID)
		writeJSON(w, http.StatusOK, workforcePoolOperationJSON{
			Name:     opName,
			Done:     true,
			Response: map[string]any{},
		})
		return
	}

	// 3. WorkforcePoolProvider CRUD:
	if len(tokens) >= 6 && tokens[5] == "providers" {
		poolID := tokens[4]
		if len(tokens) == 6 {
			// POST /v1/locations/{location}/workforcePools/{pool}/providers?workforcePoolProviderId={id}
			if r.Method == http.MethodPost {
				providerID := r.URL.Query().Get("workforcePoolProviderId")
				if providerID == "" {
					http.Error(w, "missing workforcePoolProviderId query parameter", http.StatusBadRequest)
					return
				}

				var in map[string]any
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if in == nil {
					in = make(map[string]any)
				}

				fqn := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s", location, poolID, providerID)
				in["name"] = fqn
				in["state"] = "ACTIVE"
				if oidc, ok := in["oidc"].(map[string]any); ok {
					in["vendorType"] = "ENTRA_ID"
					normalizeMockSecretThumbprint(oidc)
				}
				if extra, ok := in["extraAttributesOauth2Client"].(map[string]any); ok {
					normalizeMockSecretThumbprint(extra)
				}

				st, err := structpb.NewStruct(in)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_ = s.storage.Create(r.Context(), fqn, st)

				opID := "operation-" + uuid.New().String()
				opName := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s/operations/%s", location, poolID, providerID, opID)
				writeJSON(w, http.StatusOK, map[string]string{"name": opName})
				return
			}
		} else if len(tokens) == 7 {
			providerID := tokens[6]
			fqn := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s", location, poolID, providerID)

			switch r.Method {
			case http.MethodGet:
				st := &structpb.Struct{}
				if err := s.storage.Get(r.Context(), fqn, st); err != nil {
					writeJSON(w, http.StatusNotFound, errorResponseJSON{
						Error: errorDetailJSON{
							Code:    404,
							Message: fmt.Sprintf("Resource '%s' was not found", fqn),
							Status:  "NOT_FOUND",
						},
					})
					return
				}
				writeJSON(w, http.StatusOK, st.AsMap())
				return

			case http.MethodPatch:
				var in map[string]any
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}

				st := &structpb.Struct{}
				if err := s.storage.Get(r.Context(), fqn, st); err != nil {
					writeJSON(w, http.StatusNotFound, errorResponseJSON{
						Error: errorDetailJSON{
							Code:    404,
							Message: fmt.Sprintf("Resource '%s' was not found", fqn),
							Status:  "NOT_FOUND",
						},
					})
					return
				}

				stored := st.AsMap()
				for k, v := range in {
					if k == "oidc" {
						if inOidc, ok := v.(map[string]any); ok {
							storedOidc, _ := stored["oidc"].(map[string]any)
							if storedOidc == nil {
								storedOidc = make(map[string]any)
							}
							for ok2, ov2 := range inOidc {
								storedOidc[ok2] = ov2
							}
							normalizeMockSecretThumbprint(storedOidc)
							stored["oidc"] = storedOidc
						}
					} else if k == "extraAttributesOauth2Client" {
						if inExtra, ok := v.(map[string]any); ok {
							storedExtra, _ := stored["extraAttributesOauth2Client"].(map[string]any)
							if storedExtra == nil {
								storedExtra = make(map[string]any)
							}
							for ek2, ev2 := range inExtra {
								storedExtra[ek2] = ev2
							}
							normalizeMockSecretThumbprint(storedExtra)
							stored["extraAttributesOauth2Client"] = storedExtra
						}
					} else {
						stored[k] = v
					}
				}

				updatedSt, err := structpb.NewStruct(stored)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_ = s.storage.Update(r.Context(), fqn, updatedSt)

				opID := "operation-" + uuid.New().String()
				opName := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s/operations/%s", location, poolID, providerID, opID)
				writeJSON(w, http.StatusOK, map[string]string{"name": opName})
				return

			case http.MethodDelete:
				st := &structpb.Struct{}
				_ = s.storage.Delete(r.Context(), fqn, st)

				opID := "operation-" + uuid.New().String()
				opName := fmt.Sprintf("locations/%s/workforcePools/%s/providers/%s/operations/%s", location, poolID, providerID, opID)
				writeJSON(w, http.StatusOK, map[string]string{"name": opName})
				return
			}
		}
	}

	// 4. WorkforcePool CRUD:
	// Create: POST /v1/locations/{location}/workforcePools?workforcePoolId={id}
	if r.Method == http.MethodPost && len(tokens) == 4 {
		poolID := r.URL.Query().Get("workforcePoolId")
		if poolID == "" {
			http.Error(w, "missing workforcePoolId query parameter", http.StatusBadRequest)
			return
		}

		var in workforcePoolJSON
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		canonicalName := fmt.Sprintf("locations/%s/workforcePools/%s", location, poolID)
		pool := &workforcePoolJSON{
			Name:            canonicalName,
			Parent:          in.Parent,
			DisplayName:     in.DisplayName,
			Description:     in.Description,
			Disabled:        in.Disabled,
			SessionDuration: in.SessionDuration,
			State:           "ACTIVE",
		}
		if pool.SessionDuration == "" {
			pool.SessionDuration = "3600s"
		}

		if err := s.saveWorkforcePool(r.Context(), canonicalName, pool); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("locations/%s/workforcePools/%s/operations/%s", location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	// Patch: PATCH /v1/locations/{location}/workforcePools/{pool}
	if r.Method == http.MethodPatch && len(tokens) == 5 {
		poolID := tokens[4]
		canonicalName := fmt.Sprintf("locations/%s/workforcePools/%s", location, poolID)

		pool, err := s.getWorkforcePool(r.Context(), canonicalName)
		if err != nil {
			writeJSON(w, http.StatusNotFound, errorResponseJSON{
				Error: errorDetailJSON{
					Code:    404,
					Message: fmt.Sprintf("Resource '%s' was not found", canonicalName),
					Status:  "NOT_FOUND",
				},
			})
			return
		}

		var in workforcePoolJSON
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err != io.EOF {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		updateMask := r.URL.Query().Get("updateMask")
		if updateMask != "" {
			for _, path := range strings.Split(updateMask, ",") {
				switch strings.TrimSpace(path) {
				case "description":
					pool.Description = in.Description
				case "displayName":
					pool.DisplayName = in.DisplayName
				case "disabled":
					pool.Disabled = in.Disabled
				case "sessionDuration":
					pool.SessionDuration = in.SessionDuration
				}
			}
		} else {
			if in.Description != "" {
				pool.Description = in.Description
			}
			if in.DisplayName != "" {
				pool.DisplayName = in.DisplayName
			}
			pool.Disabled = in.Disabled
			if in.SessionDuration != "" {
				pool.SessionDuration = in.SessionDuration
			}
		}

		if err := s.updateWorkforcePool(r.Context(), canonicalName, pool); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("locations/%s/workforcePools/%s/operations/%s", location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	// Get: GET /v1/locations/{location}/workforcePools/{pool}
	if r.Method == http.MethodGet && len(tokens) == 5 {
		poolID := tokens[4]
		canonicalName := fmt.Sprintf("locations/%s/workforcePools/%s", location, poolID)

		pool, err := s.getWorkforcePool(r.Context(), canonicalName)
		if err != nil {
			writeJSON(w, http.StatusNotFound, errorResponseJSON{
				Error: errorDetailJSON{
					Code:    404,
					Message: fmt.Sprintf("Identity namespace data was not found or invalid from index query: domain: \"/namespaces/%s\" include_purged: true", canonicalName),
					Status:  "NOT_FOUND",
				},
			})
			return
		}

		writeJSON(w, http.StatusOK, pool)
		return
	}

	// Delete: DELETE /v1/locations/{location}/workforcePools/{pool}
	if r.Method == http.MethodDelete && len(tokens) == 5 {
		poolID := tokens[4]
		canonicalName := fmt.Sprintf("locations/%s/workforcePools/%s", location, poolID)

		if err := s.deleteWorkforcePool(r.Context(), canonicalName); err != nil {
			writeJSON(w, http.StatusNotFound, errorResponseJSON{
				Error: errorDetailJSON{
					Code:    404,
					Message: fmt.Sprintf("Resource '%s' was not found", canonicalName),
					Status:  "NOT_FOUND",
				},
			})
			return
		}

		opID := "operation-" + uuid.New().String()
		opName := fmt.Sprintf("locations/%s/workforcePools/%s/operations/%s", location, poolID, opID)
		writeJSON(w, http.StatusOK, map[string]string{"name": opName})
		return
	}

	http.NotFound(w, r)
}

func (s *MockService) saveWorkforcePool(ctx context.Context, fqn string, pool *workforcePoolJSON) error {
	m := map[string]any{
		"name":            pool.Name,
		"parent":          pool.Parent,
		"displayName":     pool.DisplayName,
		"description":     pool.Description,
		"disabled":        pool.Disabled,
		"sessionDuration": pool.SessionDuration,
		"state":           pool.State,
	}
	st, err := structpb.NewStruct(m)
	if err != nil {
		return err
	}
	return s.storage.Create(ctx, fqn, st)
}

func (s *MockService) updateWorkforcePool(ctx context.Context, fqn string, pool *workforcePoolJSON) error {
	m := map[string]any{
		"name":            pool.Name,
		"parent":          pool.Parent,
		"displayName":     pool.DisplayName,
		"description":     pool.Description,
		"disabled":        pool.Disabled,
		"sessionDuration": pool.SessionDuration,
		"state":           pool.State,
	}
	st, err := structpb.NewStruct(m)
	if err != nil {
		return err
	}
	return s.storage.Update(ctx, fqn, st)
}

func (s *MockService) getWorkforcePool(ctx context.Context, fqn string) (*workforcePoolJSON, error) {
	st := &structpb.Struct{}
	if err := s.storage.Get(ctx, fqn, st); err != nil {
		return nil, err
	}
	fields := st.GetFields()
	pool := &workforcePoolJSON{
		Name:            fields["name"].GetStringValue(),
		Parent:          fields["parent"].GetStringValue(),
		DisplayName:     fields["displayName"].GetStringValue(),
		Description:     fields["description"].GetStringValue(),
		Disabled:        fields["disabled"].GetBoolValue(),
		SessionDuration: fields["sessionDuration"].GetStringValue(),
		State:           fields["state"].GetStringValue(),
	}
	return pool, nil
}

func (s *MockService) deleteWorkforcePool(ctx context.Context, fqn string) error {
	st := &structpb.Struct{}
	return s.storage.Delete(ctx, fqn, st)
}

func normalizeMockSecretThumbprint(parent map[string]any) {
	if cs, ok := parent["clientSecret"].(map[string]any); ok {
		if val, ok := cs["value"].(map[string]any); ok {
			delete(val, "plainText")
			val["thumbprint"] = uuid.New().String()
		}
	}
}

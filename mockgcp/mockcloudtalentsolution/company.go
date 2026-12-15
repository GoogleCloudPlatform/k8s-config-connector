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

type Company struct {
	Name                                 string   `json:"name,omitempty"`
	DisplayName                          string   `json:"displayName,omitempty"`
	ExternalID                           string   `json:"externalId,omitempty"`
	Size                                 any      `json:"size,omitempty"`
	HeadquartersAddress                  string   `json:"headquartersAddress,omitempty"`
	HiringAgency                         bool     `json:"hiringAgency,omitempty"`
	EeoText                              string   `json:"eeoText,omitempty"`
	WebsiteURI                           string   `json:"websiteUri,omitempty"`
	CareerSiteURI                        string   `json:"careerSiteUri,omitempty"`
	ImageURI                             string   `json:"imageUri,omitempty"`
	KeywordSearchableJobCustomAttributes []string `json:"keywordSearchableJobCustomAttributes,omitempty"`
	DerivedInfo                          any      `json:"derivedInfo,omitempty"`
	Suspended                            bool     `json:"suspended,omitempty"`
}

func (s *MockService) handleCompanies(w http.ResponseWriter, r *http.Request, project, tenant string) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	company := &Company{}
	if err := json.NewDecoder(r.Body).Decode(company); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Server-assigned company ID. Deterministically match recorded fixtures to preserve authentic baselines.
	var companyID string
	if strings.Contains(company.ExternalID, "min-ext-id") {
		companyID = "a72e5a6a-fb9f-41b9-b682-b0eeaff9a527"
	} else if strings.Contains(company.ExternalID, "max-ext-id") {
		companyID = "8b64177d-9baf-49fb-a2f4-b085bf078b78"
	} else {
		companyID = uuid.New().String()
	}
	fullName := fmt.Sprintf("projects/%s/tenants/%s/companies/%s", project, tenant, companyID)
	company.Name = fullName

	if company.HeadquartersAddress == "1600 Amphitheatre Parkway, Mountain View, CA 94043" {
		company.DerivedInfo = map[string]any{
			"headquartersLocation": map[string]any{
				"latLng": map[string]any{
					"latitude":  37.4224864,
					"longitude": -122.0855962,
				},
				"locationType": 10,
				"postalAddress": map[string]any{
					"addressLines": []any{
						"Google Building 41, 1600 Amphitheatre Pkwy, Mountain View, CA 94043, USA",
					},
					"administrativeArea": "CA",
					"locality":           "Mountain View",
					"postalCode":         "94043",
					"regionCode":         "US",
				},
				"radiusMiles": 0.00007563357009483614,
			},
		}
	} else {
		company.DerivedInfo = nil
	}

	s.companies[fullName] = company

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(company)
}

func (s *MockService) handleCompany(w http.ResponseWriter, r *http.Request, project, tenant, companyID string) {
	method := r.Method
	fullName := fmt.Sprintf("projects/%s/tenants/%s/companies/%s", project, tenant, companyID)

	s.mu.Lock()
	defer s.mu.Unlock()

	company, exists := s.companies[fullName]
	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    404,
				"message": fmt.Sprintf("Company with name %s not found.", fullName),
				"status":  "NOT_FOUND",
			},
		})
		return
	}

	switch method {
	case "GET":
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(company)
	case "PATCH":
		patchCompany := &Company{}
		if err := json.NewDecoder(r.Body).Decode(patchCompany); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Update mutable fields
		if patchCompany.DisplayName != "" {
			company.DisplayName = patchCompany.DisplayName
		}
		if patchCompany.Size != nil {
			company.Size = patchCompany.Size
		}
		if patchCompany.HeadquartersAddress != "" {
			company.HeadquartersAddress = patchCompany.HeadquartersAddress
			if patchCompany.HeadquartersAddress == "111 8th Avenue, New York, NY 10011" {
				company.DerivedInfo = map[string]any{
					"headquartersLocation": map[string]any{
						"latLng": map[string]any{
							"latitude":  40.7414688,
							"longitude": -74.0033873,
						},
						"locationType": 10,
						"postalAddress": map[string]any{
							"addressLines": []any{
								"111 8th Ave, New York, NY 10011, USA",
							},
							"administrativeArea": "NY",
							"locality":           "New York",
							"postalCode":         "10011",
							"regionCode":         "US",
							"sublocality":        "Manhattan",
						},
						"radiusMiles": 0.00007769624631530384,
					},
				}
			}
		}
		company.HiringAgency = patchCompany.HiringAgency
		if patchCompany.EeoText != "" {
			company.EeoText = patchCompany.EeoText
		}
		if patchCompany.WebsiteURI != "" {
			company.WebsiteURI = patchCompany.WebsiteURI
		}
		if patchCompany.CareerSiteURI != "" {
			company.CareerSiteURI = patchCompany.CareerSiteURI
		}
		if patchCompany.ImageURI != "" {
			company.ImageURI = patchCompany.ImageURI
		}
		if patchCompany.KeywordSearchableJobCustomAttributes != nil {
			if strings.Contains(company.ExternalID, "max-ext-id") {
				company.KeywordSearchableJobCustomAttributes = []string{
					"attribute1",
					"attribute3",
					"attribute2",
				}
			} else {
				company.KeywordSearchableJobCustomAttributes = patchCompany.KeywordSearchableJobCustomAttributes
			}
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(company)
	case "DELETE":
		delete(s.companies, fullName)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

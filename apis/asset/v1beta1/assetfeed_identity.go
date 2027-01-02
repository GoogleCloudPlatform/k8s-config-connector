// Copyright 2025 Google LLC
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
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// FeedIdentity is the identity of an AssetFeed.
type FeedIdentity struct {
	parent *FeedParent
	id     string
}

func (i *FeedIdentity) String() string {
	if i.parent == nil || i.parent.String() == "" {
		return "" // Or handle error appropriately
	}
	return i.parent.String() + "/feeds/" + i.id
}

func (i *FeedIdentity) ID() string {
	return i.id
}

func (i *FeedIdentity) Parent() *FeedParent {
	return i.parent
}

// FeedParent represents the parent of an AssetFeed, which can be a Project, Folder, or Organization.
type FeedParent struct {
	ProjectID      string
	FolderID       string
	OrganizationID string
}

// String returns the string representation of the FeedParent.
// Format: "projects/{projectID}" or "folders/{folderID}" or "organizations/{organizationID}"
func (p *FeedParent) String() string {
	if p.ProjectID != "" {
		return "projects/" + p.ProjectID
	}
	if p.FolderID != "" {
		return "folders/" + p.FolderID
	}
	if p.OrganizationID != "" {
		return "organizations/" + p.OrganizationID
	}
	// Should not happen if constructed correctly
	return ""
}

// NewFeedIdentity builds a FeedIdentity from the Config Connector Feed object.
func NewFeedIdentity(ctx context.Context, reader client.Reader, obj *AssetFeed, projectMapper *projects.ProjectMapper) (*FeedIdentity, error) {
	var projectID, folderID, organizationID string
	// Get Parent
	if obj.Spec.Parent.ProjectRef != nil {
		projectRef, err := refsv1beta1.ResolveProject(ctx, reader, obj.GetNamespace(), obj.Spec.Parent.ProjectRef)
		if err != nil {
			return nil, err
		}
		projectID = projectRef.ProjectID
		if projectID == "" {
			return nil, fmt.Errorf("cannot resolve project")
		}
		// The Asset API names project feeds by project number.
		projectID, err = projectNumberString(ctx, projectMapper, projectID)
		if err != nil {
			return nil, err
		}
	} else if obj.Spec.Parent.FolderRef != nil {
		folderRef, err := refsv1beta1.ResolveFolder(ctx, reader, obj, obj.Spec.Parent.FolderRef)
		if err != nil {
			return nil, err
		}
		folderID = folderRef.FolderID
		if folderID == "" {
			return nil, fmt.Errorf("cannot resolve folder")
		}
	} else if obj.Spec.Parent.OrganizationRef != nil {
		organizationRef, err := refsv1beta1.ResolveOrganization(ctx, reader, obj, obj.Spec.Parent.OrganizationRef)
		if err != nil {
			return nil, err
		}
		organizationID = organizationRef.OrganizationID
		if organizationID == "" {
			return nil, fmt.Errorf("cannot resolve organization")
		}
	} else {
		return nil, fmt.Errorf("one of spec.parent.projectRef, spec.parent.folderRef, or spec.parent.organizationRef must be set")
	}

	// Get desired ID
	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID == "" {
		resourceID = obj.GetName()
	}
	if resourceID == "" {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}

	// Use approved External
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		// Validate desired with actual
		actualParent, actualResourceID, err := ParseFeedExternal(externalRef)
		if err != nil {
			return nil, err
		}
		if actualParent.ProjectID != "" {
			// status.externalRef may hold either the project ID or the project number.
			actualParent.ProjectID, err = projectNumberString(ctx, projectMapper, actualParent.ProjectID)
			if err != nil {
				return nil, err
			}
		}
		if actualParent.ProjectID != projectID {
			return nil, fmt.Errorf("spec.projectRef changed, expect %s, got %s", actualParent.ProjectID, projectID)
		}
		if actualParent.FolderID != folderID {
			return nil, fmt.Errorf("spec.folderRef changed, expect %s, got %s", actualParent.FolderID, folderID)
		}
		if actualParent.OrganizationID != organizationID {
			return nil, fmt.Errorf("spec.organizationRef changed, expect %s, got %s", actualParent.OrganizationID, organizationID)
		}
		if actualResourceID != resourceID {
			return nil, fmt.Errorf("cannot reset `metadata.name` or `spec.resourceID` to %s, since it has already assigned to %s",
				resourceID, actualResourceID)
		}
	}
	return &FeedIdentity{
		parent: &FeedParent{
			ProjectID:      projectID,
			FolderID:       folderID,
			OrganizationID: organizationID,
		},
		id: resourceID,
	}, nil
}

// projectNumberString returns the project number for a project ID or project number.
func projectNumberString(ctx context.Context, projectMapper *projects.ProjectMapper, project string) (string, error) {
	projectNumber, err := projectMapper.LookupProjectNumber(ctx, project)
	if err != nil {
		return "", fmt.Errorf("error looking up project number for project %q: %w", project, err)
	}
	return strconv.FormatInt(projectNumber, 10), nil
}

// ParseFeedExternal parses the external identifier string into its components.
// Format: "projects/{projectID}/feeds/{feedID}"
//
//	or "folders/{folderID}/feeds/{feedID}"
//	or "organizations/{organizationID}/feeds/{feedID}"
func ParseFeedExternal(external string) (parent *FeedParent, resourceID string, err error) {
	tokens := strings.Split(external, "/")
	// Expect 4 tokens, e.g., projects/{id}/feeds/{feedId}
	if len(tokens) != 4 || tokens[2] != "feeds" {
		return nil, "", fmt.Errorf("format of AssetFeed external=%q was not known (use projects/{projectID}/feeds/{feedID}, folders/{folderID}/feeds/{feedID}, or organizations/{organizationID}/feeds/{feedID})", external)
	}

	parent = &FeedParent{}
	parentType := tokens[0]
	parentVal := tokens[1]
	resourceID = tokens[3]

	switch parentType {
	case "projects":
		parent.ProjectID = parentVal
	case "folders":
		parent.FolderID = parentVal
	case "organizations":
		parent.OrganizationID = parentVal
	default:
		return nil, "", fmt.Errorf("format of AssetFeed external=%q was not known (unknown parent type %q)", external, parentType)
	}

	if parentVal == "" {
		return nil, "", fmt.Errorf("format of AssetFeed external=%q was not known (empty parent ID)", external)
	}
	if resourceID == "" {
		return nil, "", fmt.Errorf("format of AssetFeed external=%q was not known (empty resource ID)", external)
	}

	return parent, resourceID, nil
}

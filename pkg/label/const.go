// Copyright 2022 Google LLC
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

package label

const (
	// CnrmManagedKey is the GCP label key indicating a resource is managed by Config Connector.
	CnrmManagedKey = "managed-by-cnrm"
	// LeaseHolderKey is the GCP label key used by resource leasing to identify the lease holder.
	LeaseHolderKey = "cnrm-lease-holder-id"
	// LeaseExpirationKey is the GCP label key used by resource leasing to record lease expiration.
	LeaseExpirationKey = "cnrm-lease-expiration"
)

// IsSystemLabelKey reports whether key is a Config Connector-managed system label key
// that is exempt from user label ownership and ignore pattern validation.
func IsSystemLabelKey(key string) bool {
	switch key {
	case CnrmManagedKey, LeaseHolderKey, LeaseExpirationKey:
		return true
	default:
		return false
	}
}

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

package compute

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
)

// routerLocks serializes mutations targeting the same Compute Router within the controller process.
// Locks must be acquired using the canonical parent router identity string:
// "projects/{project}/regions/{region}/routers/{router}" (e.g. via identity.ParentString()).
//
// TODO: Extend synchronization to other Direct controllers mutating the same router.
// Terraform shares its router mutex across ComputeRouter, ComputeRouterNAT,
// ComputeRouterInterface, and ComputeRouterPeer to prevent concurrent router-level
// updates from overwriting each other. Participating Direct controllers must fetch
// fresh state under the lock and hold it through GCP operation completion (op.Wait).
var routerLocks = common.NewKeyedMutex()

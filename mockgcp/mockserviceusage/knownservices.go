// Copyright 2022 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package mockserviceusage

// allServices contains all the services we know about.
// services not on the list give an error.
var allServices = []string{
	"accesscontextmanager.googleapis.com",
	"agentregistry.googleapis.com",
	"apigee.googleapis.com",
	"appengine.googleapis.com",
	"beyondcorp.googleapis.com",
	"binaryauthorization.googleapis.com",
	"bigquery.googleapis.com",
	"cloudresourcemanager.googleapis.com",
	"compute.googleapis.com",
	"connectors.googleapis.com",
	"dataflow.googleapis.com",
	"designcenter.googleapis.com",
	"dlp.googleapis.com",
	"firebase.googleapis.com",
	"firebasedatabase.googleapis.com",
	"firebasehosting.googleapis.com",
	"healthcare.googleapis.com",
	"pubsub.googleapis.com",
	"runtimeconfig.googleapis.com",
	"storage.googleapis.com",
	"gkehub.googleapis.com",
	"anthos.googleapis.com",
	"anthosconfigmanagement.googleapis.com",
	"anthospolicycontroller.googleapis.com",
	"lustre.googleapis.com",
	"managedidentities.googleapis.com",
	"managedkafka.googleapis.com",
	"memcache.googleapis.com",
	"migrationcenter.googleapis.com",
	"multiclusteringress.googleapis.com",
	"multiclusterservicediscovery.googleapis.com",
	"mesh.googleapis.com",
	"securityposture.googleapis.com",
	"servicenetworking.googleapis.com",
	"serviceusage.googleapis.com",
	"spanner.googleapis.com",
	"vpcaccess.googleapis.com",
	"container.googleapis.com",
	"workflows.googleapis.com",
	"cloudapis.googleapis.com",
	"orgpolicy.googleapis.com",
	"osconfig.googleapis.com",
	"oslogin.googleapis.com",
	"privateca.googleapis.com",
	"cloudkms.googleapis.com",
	"dialogflow.googleapis.com",
	"translate.googleapis.com",
}

func isKnownService(serviceName string) bool {
	for _, service := range allServices {
		if service == serviceName {
			return true
		}
	}
	return false
}

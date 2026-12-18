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

package lint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
)

// knownMissingExternalRefControllers contains direct controllers that have existing open
// issues for missing status.externalRef (#18833, #18834, #18835).
// When those issues are resolved, controllers should be removed from this map.
var knownMissingExternalRefControllers = map[string]bool{
	// Issue #18833: Create() skips setting externalRef or returns before setting it
	"bigquerydataset_controller.go":                            true,
	"computemanagedsslcertificate_controller.go":               true,
	"secretmanagersecretversion_controller.go":                 true,
	"storageanywherecache_controller.go":                       true,
	"apikeyskey_controller.go":                                 true,
	"networkconnectivityregionalendpoint_controller.go":        true,
	"networkconnectivityserviceconnectionpolicy_controller.go": true,
	"networksecurityfirewallendpointassociation_controller.go": true,
	"redisclusterendpoint_controller.go":                       true,

	// Issue #18834: Update() never sets status.ExternalRef (legacy scaffolding bug)
	"apigatewayapi_controller.go":                                            true,
	"apigeeendpointattachment_controller.go":                                 true,
	"apigeeenvgroup_controller.go":                                           true,
	"apigeeenvgroupattachment_controller.go":                                 true,
	"apigeeinstance_controller.go":                                           true,
	"apigeeinstanceattachment_controller.go":                                 true,
	"apphubapplication_controller.go":                                        true,
	"assetfeed_controller.go":                                                true,
	"biglaketable_controller.go":                                             true,
	"bigqueryanalyticshubdataexchange_controller.go":                         true,
	"bigqueryanalyticshublisting_controller.go":                              true,
	"bigqueryconnectionconnection_controller.go":                             true,
	"bigquerydatatransferconfig_controller.go":                               true,
	"bigtableappprofile_controller.go":                                       true,
	"cloudbuildworkerpool_controller.go":                                     true,
	"clouddeploydeliverypipeline_controller.go":                              true,
	"cloudidentitygroup_controller.go":                                       true,
	"cloudidentitymembership_controller.go":                                  true,
	"computefirewallpolicyrule_controller.go":                                true,
	"computetargettcpproxy_controller.go":                                    true,
	"kmsimportjob_controller.go":                                             true,
	"orgpolicycustomconstraint_controller.go":                                true,
	"securesourcemanagerrepository_controller.go":                            true,
	"spannerbackupschedule_controller.go":                                    true,
	"spannerinstance_controller.go":                                          true,
	"vertexaimetadatastore_controller.go":                                    true,
	"workstation_controller.go":                                              true,
	"workstationcluster_controller.go":                                       true,
	"workstationconfig_controller.go":                                        true,
	"batchjob_controller.go":                                                 true,
	"biglakedatabase_controller.go":                                          true,
	"datacatalogentry_controller.go":                                         true,
	"datacatalogentrygroup_controller.go":                                    true,
	"datacatalogtag_controller.go":                                           true,
	"datacatalogtagtemplate_controller.go":                                   true,
	"dataplexentrygroup_controller.go":                                       true,
	"dataplexentrytype_controller.go":                                        true,
	"dataplexlake_controller.go":                                             true,
	"dataplextask_controller.go":                                             true,
	"dataplexzone_controller.go":                                             true,
	"dataprocbatch_controller.go":                                            true,
	"discoveryenginedatastore_controller.go":                                 true,
	"documentaiprocessor_controller.go":                                      true,
	"netappbackuppolicy_controller.go":                                       true,
	"networkservicesservicebinding_controller.go":                            true,
	"recaptchaenterprisefirewallpolicy_controller.go":                        true,
	"securitycentermanagementeventthreatdetectioncustommodule_controller.go": true,
	"servicenetworkingpeereddnsdomain_controller.go":                         true,
	"spannerinstanceconfig_controller.go":                                    true,
	"storagefolder_controller.go":                                            true,
	"tasksqueue_controller.go":                                               true,
	"vertexaifeaturestore_controller.go":                                     true,
	"workflowsexecution_controller.go":                                       true,
	"workflowsworkflow_controller.go":                                        true,

	// Issue #18835: Update() sets externalRef, but early returns (no-diff) skip it
	"composerenvironment_controller.go":                        true,
	"iapsettings_controller.go":                                true,
	"managedkafkacluster_controller.go":                        true,
	"managedkafkatopic_controller.go":                          true,
	"secretmanagersecret_controller.go":                        true,
	"apihubapi_controller.go":                                  true,
	"apihubdeployment_controller.go":                           true,
	"bigtablebackup_controller.go":                             true,
	"bigtablelogicalview_controller.go":                        true,
	"bigtablematerializedview_controller.go":                   true,
	"bigtablememorylayer_controller.go":                        true,
	"bigtableschemabundle_controller.go":                       true,
	"ccinsightsview_controller.go":                             true,
	"chroniclewatchlist_controller.go":                         true,
	"cloudsecuritycompliancecloudcontrol_controller.go":        true,
	"cloudsecuritycomplianceframework_controller.go":           true,
	"cloudsecuritycomplianceframeworkdeployment_controller.go": true,
	"cloudtalentsolutioncompany_controller.go":                 true,
	"cloudtalentsolutiontenant_controller.go":                  true,
	"computenetworkedgesecurityservice_controller.go":          true,
	"configdeploymentgroup_controller.go":                      true,
	"dataplexdatascan_controller.go":                           true,
	"dataplexmetadatajob_controller.go":                        true,
	"dataplexpartition_controller.go":                          true,
	"devicestreamingsession_controller.go":                     true,
	"dialogflowcxagent_controller.go":                          true,
	"dialogflowcxentitytype_controller.go":                     true,
	"dialogflowcxenvironment_controller.go":                    true,
	"dialogflowcxflow_controller.go":                           true,
	"dialogflowcxgenerativesetting_controller.go":              true,
	"dialogflowcxgenerator_controller.go":                      true,
	"dialogflowcxpage_controller.go":                           true,
	"dialogflowcxplaybook_controller.go":                       true,
	"dialogflowcxsecuritysetting_controller.go":                true,
	"dialogflowcxtransitionroutegroup_controller.go":           true,
	"dialogflowcxwebhook_controller.go":                        true,
	"discoveryengineengine_controller.go":                      true,
	"discoveryenginelicenseconfig_controller.go":               true,
	"discoveryenginesamplequeryset_controller.go":              true,
	"eventarcchannel_controller.go":                            true,
	"eventarcgoogleapisource_controller.go":                    true,
	"firestorefield_controller.go":                             true,
	"gsuiteaddonsdeployment_controller.go":                     true,
	"iamdenypolicy_controller.go":                              true,
	"migrationcentergroup_controller.go":                       true,
	"netappvolume_controller.go":                               true,
	"networksecurityauthzpolicy_controller.go":                 true,
	"networksecuritydnsthreatdetector_controller.go":           true,
	"networksecurityfirewallendpoint_controller.go":            true,
	"networksecurityinterceptendpointgroup_controller.go":      true,
	"networksecuritymirroringendpointgroup_controller.go":      true,
	"networksecuritysecurityprofile_controller.go":             true,
	"networksecuritysecurityprofilegroup_controller.go":        true,
	"privilegedaccessmanagerentitlement_controller.go":         true,
	"runworkerpool_controller.go":                              true,
	"securesourcemanagerinstance_controller.go":                true,
	"securitycenterbigqueryexport_controller.go":               true,
	"securitycentermuteconfig_controller.go":                   true,
	"securitycenterresourcevalueconfig_controller.go":          true,
	"serviceusageconsumerquotametric_controller.go":            true,
	"vertexaiexamplestore_controller.go":                       true,
	"vertexaifeatureonlinestore_controller.go":                 true,

	// Additional legacy direct controllers with missing externalRef in Update/Create
	"gkehubscoperbacrolebinding_controller.go": true,

	// Singletons or update-only / acquire-only direct controllers without Create() support
	"appengineservicesplittraffic_controller.go":  true,
	"apiquotaadjustersettings_controller.go":      true,
	"computepreviewfeature_controller.go":         true,
	"computesnapshotsetting_controller.go":        true,
	"dataplexcontent_controller.go":               true,
	"dataplexenvironment_controller.go":           true,
	"eventarcgooglechannelconfig_controller.go":   true,
	"kmsautokeyconfig_controller.go":              true,
	"managedkafkaconsumergroup_controller.go":     true,
	"modelarmorfloorsetting_controller.go":        true,
	"vmwareenginednsbindpermission_controller.go": true,
}

func TestDirectControllersSetExternalRef(t *testing.T) {
	crds, err := crdloader.LoadCRDs()
	if err != nil {
		t.Fatalf("error loading CRDs: %v", err)
	}

	crdHasExternalRef := make(map[string]bool)
	for _, crd := range crds {
		kind := crd.Spec.Names.Kind
		for _, version := range crd.Spec.Versions {
			if version.Schema != nil && version.Schema.OpenAPIV3Schema != nil {
				if statusProp, ok := version.Schema.OpenAPIV3Schema.Properties["status"]; ok {
					if _, ok := statusProp.Properties["externalRef"]; ok {
						crdHasExternalRef[kind] = true
						break
					}
				}
			}
		}
	}

	root := "../../pkg/controller/direct"
	fset := token.NewFileSet()

	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, "_controller.go") {
			return nil
		}

		filename := filepath.Base(path)
		if knownMissingExternalRefControllers[filename] {
			return nil
		}

		node, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("error parsing %s: %v", path, err)
			return nil
		}

		// Find the Kind(s) referenced in this controller
		var kindsInFile []string
		methodsByRecv := make(map[string]map[string]*ast.FuncDecl)
		for _, decl := range node.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			recvType := ""
			switch rt := fn.Recv.List[0].Type.(type) {
			case *ast.StarExpr:
				if ident, ok := rt.X.(*ast.Ident); ok {
					recvType = ident.Name
				}
			case *ast.Ident:
				recvType = rt.Name
			}
			if recvType != "" {
				if methodsByRecv[recvType] == nil {
					methodsByRecv[recvType] = make(map[string]*ast.FuncDecl)
				}
				methodsByRecv[recvType][fn.Name.Name] = fn
			}
		}

		// Check all references to krm.<Kind>Status
		ast.Inspect(node, func(n ast.Node) bool {
			if se, ok := n.(*ast.SelectorExpr); ok {
				if ident, ok := se.X.(*ast.Ident); ok && ident.Name == "krm" {
					if strings.HasSuffix(se.Sel.Name, "Status") {
						kind := strings.TrimSuffix(se.Sel.Name, "Status")
						kindsInFile = append(kindsInFile, kind)
					}
				}
			}
			return true
		})

		// If no kind in this controller has status.externalRef in its CRD, skip
		hasCRDExternalRef := false
		for _, k := range kindsInFile {
			if crdHasExternalRef[k] {
				hasCRDExternalRef = true
				break
			}
		}
		if !hasCRDExternalRef {
			return nil
		}

		// Check Adapter.Update methods
		for recv, methods := range methodsByRecv {
			if !strings.HasSuffix(recv, "Adapter") {
				continue
			}
			updateFn, hasUpdate := methods["Update"]
			if !hasUpdate || updateFn.Body == nil {
				continue
			}

			hasExternalRef := false
			visited := make(map[string]bool)
			var checkBody func(body *ast.BlockStmt)
			checkBody = func(body *ast.BlockStmt) {
				ast.Inspect(body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.SelectorExpr:
						if x.Sel != nil && x.Sel.Name == "ExternalRef" {
							hasExternalRef = true
						}
					case *ast.CallExpr:
						// Calling helper method on receiver or standalone helper
						if ident, ok := x.Fun.(*ast.Ident); ok {
							if strings.Contains(strings.ToLower(ident.Name), "status") {
								hasExternalRef = true
							}
						}
						if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel != nil {
							helperName := sel.Sel.Name
							if strings.Contains(strings.ToLower(helperName), "status") {
								hasExternalRef = true
							} else if helperFn, ok := methods[helperName]; ok && helperFn.Body != nil && !visited[helperName] {
								visited[helperName] = true
								checkBody(helperFn.Body)
							}
						}
					}
					return true
				})
			}

			checkBody(updateFn.Body)

			if !hasExternalRef {
				t.Errorf("%s: %s.Update() does not set status.ExternalRef", path, recv)
			}

			// Check Adapter.Create method
			if createFn, hasCreate := methods["Create"]; hasCreate && createFn.Body != nil {
				hasExternalRefCreate := false
				visitedCreate := make(map[string]bool)
				var checkCreateBody func(body *ast.BlockStmt)
				checkCreateBody = func(body *ast.BlockStmt) {
					ast.Inspect(body, func(n ast.Node) bool {
						switch x := n.(type) {
						case *ast.SelectorExpr:
							if x.Sel != nil && x.Sel.Name == "ExternalRef" {
								hasExternalRefCreate = true
							}
						case *ast.CallExpr:
							if ident, ok := x.Fun.(*ast.Ident); ok {
								if strings.Contains(strings.ToLower(ident.Name), "status") {
									hasExternalRefCreate = true
								}
							}
							if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel != nil {
								helperName := sel.Sel.Name
								if strings.Contains(strings.ToLower(helperName), "status") {
									hasExternalRefCreate = true
								} else if helperFn, ok := methods[helperName]; ok && helperFn.Body != nil && !visitedCreate[helperName] {
									visitedCreate[helperName] = true
									checkCreateBody(helperFn.Body)
								}
							}
						}
						return true
					})
				}
				checkCreateBody(createFn.Body)
				if !hasExternalRefCreate {
					t.Errorf("%s: %s.Create() does not set status.ExternalRef", path, recv)
				}
			}
		}

		return nil
	})

	if err != nil {
		t.Fatalf("error scanning direct controllers: %v", err)
	}
}

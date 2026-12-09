// Copyright 2026 Google LLC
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

package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// projectState is what exists in the project, by category. Teardown compares the state from
// before the run with the state after it: a run must leave the project as it found it.
type projectState struct {
	TakenAt time.Time `json:"takenAt"`
	// Resources maps a category to the names in it.
	Resources map[string][]string `json:"resources"`
	// Bindings describes the project's IAM policy without storing it: one entry per role and
	// member, keyed by a hash of the two.
	Bindings map[string]binding `json:"bindings"`
}

// binding is what the comparison needs to know about one role and member.
type binding struct {
	Role string `json:"role"`
	// ServiceAgent is true when the member is one of Google's own service agents for the
	// project. Google grants these roles by itself when a service is first used.
	ServiceAgent bool `json:"serviceAgent"`
	// OfRun is true when the member is a service account that an HA run creates.
	OfRun bool `json:"ofRun"`
	// Deleted is true when the member's account no longer exists.
	Deleted bool `json:"deleted"`
}

// listings are the gcloud commands behind projectState.Resources. Each prints one name per line.
var listings = []struct {
	category string
	args     []string
}{
	{"GKE clusters", []string{"container", "clusters", "list", "--format=value(name,location)"}},
	{"service accounts", []string{"iam", "service-accounts", "list", "--format=value(email)"}},
	{"buckets", []string{"storage", "buckets", "list", "--format=value(name)"}},
	{"Artifact Registry repositories", []string{"artifacts", "repositories", "list", "--format=value(name)"}},
	{"enabled APIs", []string{"services", "list", "--enabled", "--format=value(config.name)"}},
	{"networks", []string{"compute", "networks", "list", "--format=value(name)"}},
	{"subnets", []string{"compute", "networks", "subnets", "list", "--format=value(name,region.basename())"}},
	{"firewall rules", []string{"compute", "firewall-rules", "list", "--format=value(name)"}},
	{"routers", []string{"compute", "routers", "list", "--format=value(name,region.basename())"}},
	{"VPN gateways", []string{"compute", "vpn-gateways", "list", "--format=value(name,region.basename())"}},
	{"VPN tunnels", []string{"compute", "vpn-tunnels", "list", "--format=value(name,region.basename())"}},
	{"addresses", []string{"compute", "addresses", "list", "--format=value(name,region.basename())"}},
	{"instances", []string{"compute", "instances", "list", "--format=value(name,zone.basename())"}},
	{"disks", []string{"compute", "disks", "list", "--format=value(name,zone.basename())"}},
	{"instance groups", []string{"compute", "instance-groups", "list", "--format=value(name,location())"}},
	{"instance templates", []string{"compute", "instance-templates", "list", "--format=value(name)"}},
	{"forwarding rules", []string{"compute", "forwarding-rules", "list", "--format=value(name,region.basename())"}},
	{"backend services", []string{"compute", "backend-services", "list", "--format=value(name,region.basename())"}},
	{"target pools", []string{"compute", "target-pools", "list", "--format=value(name,region.basename())"}},
	{"health checks", []string{"compute", "health-checks", "list", "--format=value(name)"}},
	{"network endpoint groups", []string{"compute", "network-endpoint-groups", "list", "--format=value(name,location())"}},
	{"Pub/Sub topics", []string{"pubsub", "topics", "list", "--format=value(name)"}},
	{"Pub/Sub subscriptions", []string{"pubsub", "subscriptions", "list", "--format=value(name)"}},
}

// monitoredKinds are the Cloud Monitoring collections in projectState.Resources. gcloud has no
// list command for all of them, so they are read through the API.
var monitoredKinds = []struct {
	category string
	// kind is the Config Connector kind of these objects.
	kind string
	// url has one %s, for the project.
	url string
	// field is the list in the answer.
	field string
}{
	{"Monitoring groups", "MonitoringGroup", "https://monitoring.googleapis.com/v3/projects/%s/groups?pageSize=1000", "group"},
	{"Monitoring notification channels", "MonitoringNotificationChannel", "https://monitoring.googleapis.com/v3/projects/%s/notificationChannels?pageSize=1000", "notificationChannels"},
	{"Monitoring dashboards", "MonitoringDashboard", "https://monitoring.googleapis.com/v1/projects/%s/dashboards?pageSize=1000", "dashboards"},
}

// monitoringObject is what the tests read of a Monitoring group, channel or dashboard.
type monitoringObject struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
}

// listMonitoring returns the objects of one Monitoring collection.
func (e *Env) listMonitoring(ctx context.Context, urlFormat, field string) ([]monitoringObject, error) {
	return e.listMonitoringFor(ctx, e.cfg.project, urlFormat, field)
}

func (e *Env) listMonitoringFor(ctx context.Context, project, urlFormat, field string) ([]monitoringObject, error) {
	var answer map[string]json.RawMessage
	url := fmt.Sprintf(urlFormat, project)
	if _, err := e.api(ctx, "GET", url, nil, &answer); err != nil {
		return nil, err
	}
	if _, more := answer["nextPageToken"]; more {
		return nil, fmt.Errorf("%s: more than 1000 entries; the tests read one page only", url)
	}
	var objects []monitoringObject
	if raw, ok := answer[field]; ok {
		if err := json.Unmarshal(raw, &objects); err != nil {
			return nil, err
		}
	}
	return objects, nil
}

// readProjectState lists what exists in the primary project.
func (e *Env) readProjectState(ctx context.Context) (*projectState, error) {
	return e.readProjectStateFor(ctx, e.cfg.project)
}

// readProjectStateFor lists what exists in the given project.
func (e *Env) readProjectStateFor(ctx context.Context, project string) (*projectState, error) {
	state := &projectState{TakenAt: time.Now().UTC(), Resources: map[string][]string{}, Bindings: map[string]binding{}}

	for _, l := range listings {
		res, err := e.gcloud(ctx, append(l.args, "--project="+project)...)
		if err != nil {
			return nil, fmt.Errorf("listing %s in %s: %w", l.category, project, err)
		}
		state.Resources[l.category] = nonEmptyLines(res.Stdout)
	}
	if slices.Contains(e.cfg.extraAPIs, "bigqueryconnection.googleapis.com") {
		url := fmt.Sprintf("https://bigqueryconnection.googleapis.com/v1/projects/%s/locations/us/connections?pageSize=1000", project)
		var resp struct {
			Connections []struct {
				Name         string `json:"name"`
				FriendlyName string `json:"friendlyName"`
				Description  string `json:"description"`
			} `json:"connections"`
		}
		status, err := e.api(ctx, "GET", url, nil, &resp)
		if err != nil && status != 404 {
			return nil, fmt.Errorf("listing BigQuery connections in %s: %w", project, err)
		}
		var names []string
		for _, conn := range resp.Connections {
			names = append(names, conn.Name+" "+conn.FriendlyName+" "+conn.Description)
		}
		state.Resources["BigQuery connections"] = names
	}
	for _, m := range monitoredKinds {
		objects, err := e.listMonitoringFor(ctx, project, m.url, m.field)
		if err != nil {
			return nil, fmt.Errorf("listing %s in %s: %w", m.category, project, err)
		}
		names := []string{}
		for _, o := range objects {
			names = append(names, strings.Join(strings.Fields(o.Name+" "+o.DisplayName+" "+o.Description), " "))
		}
		sort.Strings(names)
		state.Resources[m.category] = names
	}

	// The policy lists every principal with access to the project. It is read into memory
	// and never stored or logged.
	res, err := e.gcloudCommand(ctx, command{
		name:       "gcloud",
		args:       []string{"projects", "get-iam-policy", project, "--format=json"},
		omitOutput: true,
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s IAM policy: %w", project, err)
	}
	var policy struct {
		Bindings []struct {
			Role    string   `json:"role"`
			Members []string `json:"members"`
		} `json:"bindings"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &policy); err != nil {
		return nil, fmt.Errorf("reading %s IAM policy: %w", project, err)
	}
	for _, b := range policy.Bindings {
		for _, member := range b.Members {
			sum := sha256.Sum256([]byte(b.Role + " " + member))
			state.Bindings[hex.EncodeToString(sum[:])] = binding{
				Role:         b.Role,
				ServiceAgent: e.isServiceAgent(member, project),
				OfRun:        isRunMember(member),
				Deleted:      strings.HasPrefix(member, "deleted:"),
			}
		}
	}
	return state, nil
}

// isServiceAgent reports whether an IAM member is one of Google's service agents for the project.
func (e *Env) isServiceAgent(member string, project ...string) bool {
	pNum := e.projectNumber
	if len(project) > 0 && project[0] != "" {
		pNum = e.ProjectNumberFor(project[0])
	}
	return pNum != "" && strings.HasPrefix(member, "serviceAccount:service-"+pNum+"@")
}

var runMemberPattern = regexp.MustCompile(`serviceAccount:(kcc-ha-[a-z0-9]+-(?:a|b|hub)|` + leaseControllerGSA + `|` + syncerGSA + `)@`)

// isRunMember reports whether an IAM member is a service account that an HA run creates.
func isRunMember(member string) bool {
	return runMemberPattern.MatchString(member)
}

func nonEmptyLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	sort.Strings(lines)
	return lines
}

// compareStates returns what differs between two states of the project. differences are what
// a run must not leave behind. notes are changes that Google made by itself and that a run
// cannot undo.
func compareStates(before, after *projectState) (differences, notes []string) {
	categories := map[string]bool{}
	for category := range before.Resources {
		categories[category] = true
	}
	for category := range after.Resources {
		categories[category] = true
	}
	for _, category := range sortedKeys(categories) {
		was := toSet(before.Resources[category])
		is := toSet(after.Resources[category])
		for _, name := range sortedKeys(is) {
			if !was[name] {
				differences = append(differences, fmt.Sprintf("%s: %q is new", category, name))
			}
		}
		for _, name := range sortedKeys(was) {
			if !is[name] {
				differences = append(differences, fmt.Sprintf("%s: %q is gone", category, name))
			}
		}
	}

	added := map[string]int{}
	for key, b := range after.Bindings {
		if _, existed := before.Bindings[key]; existed {
			continue
		}
		switch {
		case b.ServiceAgent:
			notes = append(notes, fmt.Sprintf("IAM: Google granted %s to one of its service agents", b.Role))
		case b.OfRun && b.Deleted:
			added[fmt.Sprintf("IAM: %s is still granted to a deleted service account of an HA run", b.Role)]++
		case b.OfRun:
			added[fmt.Sprintf("IAM: %s is still granted to a service account of an HA run", b.Role)]++
		default:
			added[fmt.Sprintf("IAM: a grant of %s is new", b.Role)]++
		}
	}
	for key, b := range before.Bindings {
		if _, exists := after.Bindings[key]; !exists {
			added[fmt.Sprintf("IAM: a grant of %s is gone", b.Role)]++
		}
	}
	for _, text := range sortedKeys(added) {
		differences = append(differences, fmt.Sprintf("%s (%d)", text, added[text]))
	}
	sort.Strings(notes)
	return differences, notes
}

// leftovers returns what in a state of the project carries the names of this run.
func (e *Env) leftovers(state *projectState) []string {
	return e.leftoversFor(state, e.cfg.project)
}

// leftoversFor returns what in a state of the specific project carries the names of this run.
func (e *Env) leftoversFor(state *projectState, project string) []string {
	var found []string
	fixed := map[string]bool{
		leaseControllerGSA + "@" + project + ".iam.gserviceaccount.com": true,
		syncerGSA + "@" + project + ".iam.gserviceaccount.com":          true,
	}
	for _, category := range sortedKeys(state.Resources) {
		for _, name := range state.Resources[category] {
			if strings.Contains(name, e.marker()) || name == e.lockBucket() || fixed[name] {
				found = append(found, fmt.Sprintf("%s: %s", category, name))
			}
		}
	}
	ofRun := 0
	for _, b := range state.Bindings {
		if b.OfRun {
			ofRun++
		}
	}
	if ofRun > 0 {
		found = append(found, fmt.Sprintf("IAM: %d grants to service accounts of an HA run", ofRun))
	}
	return found
}

func (e *Env) stateFile(project ...string) string {
	proj := e.cfg.project
	if len(project) > 0 && project[0] != "" {
		proj = project[0]
	}
	return filepath.Join(e.cfg.artifacts, "project-state-before-"+proj+"-"+e.cfg.runID+".json")
}

// saveState stores the state from before the run for the given project.
func (e *Env) saveState(state *projectState, project ...string) error {
	proj := e.cfg.project
	if len(project) > 0 && project[0] != "" {
		proj = project[0]
	}
	encoded, err := json.MarshalIndent(state, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.stateFile(proj), encoded, 0o600)
}

// loadState returns the state from before the run for the given project, or nil when none was stored.
func (e *Env) loadState(project ...string) (*projectState, error) {
	proj := e.cfg.project
	if len(project) > 0 && project[0] != "" {
		proj = project[0]
	}
	encoded, err := os.ReadFile(e.stateFile(proj))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state := &projectState{}
	if err := json.Unmarshal(encoded, state); err != nil {
		return nil, err
	}
	return state, nil
}

func toSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

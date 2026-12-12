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
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Resume prepares an invocation that does not bring the environment up: it looks up what
// preflight would have, and fetches the credentials of the clusters that exist.
func (e *Env) Resume(ctx context.Context, t *testing.T) error {
	for _, proj := range e.Projects() {
		res, err := e.gcloud(ctx, "projects", "describe", proj, "--format=value(projectNumber)")
		if err != nil {
			return err
		}
		num := strings.TrimSpace(res.Stdout)
		if proj == e.cfg.project {
			e.projectNumber = num
		}
		e.projectNumbers[proj] = num
	}

	owner, err := e.lockOwner(ctx)
	if err != nil {
		return err
	}
	if owner != e.cfg.runID {
		if owner == "" {
			owner = "nobody"
		}
		return fmt.Errorf("run %s does not hold the lock gs://%s (%s does); it has nothing to continue or to tear down", e.cfg.runID, e.lockBucket(), owner)
	}
	e.ownsLock = true
	t.Logf("continuing run %s: it holds the lock gs://%s", e.cfg.runID, e.lockBucket())
	// A cluster that does not answer must not keep teardown from deleting it.
	if err := e.getCredentials(ctx); err != nil {
		t.Logf("could not get the credentials of the clusters: %v", err)
	}
	return nil
}

// DeleteResources deletes the test objects through Config Connector and checks that their GCP
// resources are gone. Whatever is left in GCP it deletes directly, and reports.
func (e *Env) DeleteResources(ctx context.Context, t *testing.T) error {
	var problems []string

	// In GitOps runs, clean up Argo CD Applications, Config Sync RootSync/RepoSyncs, and Gitea ILB Service
	if e.hubCluster != nil {
		if status, err := e.clusterStatus(ctx, e.hubCluster); err == nil && status == "RUNNING" {
			// List Argo CD Applications, strip finalizers by name, and delete them
			appRes, _ := e.kubectl(ctx, e.hubCluster, "-n", "argocd", "get", "applications.argoproj.io", "-o", "jsonpath={.items[*].metadata.name}")
			for _, appName := range strings.Fields(appRes.Stdout) {
				_, _ = e.kubectl(ctx, e.hubCluster, "-n", "argocd", "patch", "applications.argoproj.io", appName, "--type=merge", "-p", `{"metadata":{"finalizers":[]}}`)
			}
			_, _ = e.kubectl(ctx, e.hubCluster, "delete", "applications.argoproj.io", "--all", "-n", "argocd", "--ignore-not-found", "--wait=false")

			// Read ILB IP and annotations before deleting Service/gitea
			var lbIP, backendSvc, fwRule string
			svcRes, err := e.kubectl(ctx, e.hubCluster, "-n", "gitops-system", "get", "service", "gitea", "-o", "jsonpath={.status.loadBalancer.ingress[0].ip},{.metadata.annotations['service\\.kubernetes\\.io/backend-service']},{.metadata.annotations['service\\.kubernetes\\.io/firewall-rule']}")
			if err == nil {
				parts := strings.Split(strings.TrimSpace(svcRes.Stdout), ",")
				if len(parts) > 0 {
					lbIP = parts[0]
				}
				if len(parts) > 1 {
					backendSvc = parts[1]
				}
				if len(parts) > 2 {
					fwRule = parts[2]
				}
			}

			// Delete Service and PVC
			_, _ = e.kubectl(ctx, e.hubCluster, "delete", "service", "-n", "gitops-system", "gitea", "--ignore-not-found", "--wait=true")
			_, _ = e.kubectl(ctx, e.hubCluster, "delete", "pvc", "--all", "-n", "gitops-system", "--ignore-not-found")

			// Poll until GCP ILB forwarding rule, backend service, and firewall rule vanish
			if lbIP != "" || backendSvc != "" || fwRule != "" {
				_ = Poll(ctx, t, "Gitea ILB cloud resources to vanish", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
					if lbIP != "" {
						res, err := e.gcloud(ctx, "compute", "forwarding-rules", "list", "--project="+e.cfg.project, "--filter=IPAddress="+lbIP, "--format=value(name)")
						if err == nil && strings.TrimSpace(res.Stdout) != "" {
							return false, "forwarding rule still exists: " + strings.TrimSpace(res.Stdout), nil
						}
					}
					if backendSvc != "" {
						res, err := e.gcloud(ctx, "compute", "backend-services", "list", "--project="+e.cfg.project, "--filter=name="+backendSvc, "--format=value(name)")
						if err == nil && strings.TrimSpace(res.Stdout) != "" {
							return false, "backend service still exists: " + strings.TrimSpace(res.Stdout), nil
						}
					}
					if fwRule != "" {
						res, err := e.gcloud(ctx, "compute", "firewall-rules", "list", "--project="+e.cfg.project, "--filter=name="+fwRule, "--format=value(name)")
						if err == nil && strings.TrimSpace(res.Stdout) != "" {
							return false, "firewall rule still exists: " + strings.TrimSpace(res.Stdout), nil
						}
					}
					return true, "Gitea ILB resources vanished", nil
				})
			}
		}
		// Delete Config Sync RootSyncs on test clusters
		for _, c := range e.clusters {
			if status, err := e.clusterStatus(ctx, c); err == nil && status == "RUNNING" {
				_, _ = e.kubectl(ctx, c, "delete", "rootsyncs.configsync.gke.io,reposyncs.configsync.gke.io", "--all", "-A", "--ignore-not-found", "--wait=true")
			}
		}
	}

	// Delete on all clusters: an object that stays on one of them is created again in GCP
	// as soon as that cluster leads.
	reachable := []*Cluster{}
	for _, c := range e.clusters {
		if status, err := e.clusterStatus(ctx, c); err != nil || status != "RUNNING" {
			continue
		}
		nsToCheck := testNamespace
		if len(e.cfg.namespaces) > 0 {
			nsToCheck = e.cfg.namespaces[0]
		}
		if _, err := e.kubectl(ctx, c, "get", "namespace", nsToCheck, "--request-timeout=20s"); err != nil {
			continue
		}
		reachable = append(reachable, c)
		if _, err := e.sh.run(ctx, command{
			name:  "kubectl",
			args:  []string{"--context=" + c.Context, "delete", "-f", "-", "--ignore-not-found", "--wait=false"},
			stdin: e.ResourceManifest(),
		}); err != nil {
			problems = append(problems, fmt.Sprintf("deleting the test objects on cluster %s: %v", c.Key, err))
		}
	}

	// Only the leader acts on a delete. On a standby the objects wait. The leader is waited
	// for also when it is the only cluster left: a suite may have deleted the other one.
	if leader, err := e.Leader(ctx); err == nil && slices.Contains(reachable, leader) {
		err := Poll(ctx, t, "the test objects to be gone on the leader", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
			objects, err := e.objects(ctx, leader)
			if err != nil {
				return false, "", err
			}
			return len(objects) == 0, fmt.Sprintf("%d objects left", len(objects)), nil
		})
		if err != nil {
			problems = append(problems, err.Error())
		}
	}

	left, err := e.WrongCounts(ctx, 0)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		problems = append(problems, "Config Connector did not delete these GCP resources; deleting them directly: "+strings.Join(left, "; "))
		if err := e.deleteResourcesDirectly(ctx); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n  "))
	}
	return nil
}

// deleteResourcesDirectly deletes the GCP resources of the test objects without Config Connector.
func (e *Env) deleteResourcesDirectly(ctx context.Context) error {
	var errs []error
	for _, proj := range e.Projects() {
		project := "--project=" + proj

		res, err := e.gcloud(ctx, "pubsub", "topics", "list", project, "--format=value(name)")
		errs = append(errs, err)
		for _, name := range nonEmptyLines(res.Stdout) {
			topicName := name
			if idx := strings.LastIndex(name, "/topics/"); idx != -1 {
				topicName = name[idx+len("/topics/"):]
			}
			if strings.Contains(topicName, e.marker()) {
				_, err := e.gcloud(ctx, "pubsub", "topics", "delete", topicName, project, "--quiet")
				errs = append(errs, err)
			}
		}

		res, err = e.gcloud(ctx, "storage", "buckets", "list", project, "--format=value(name)")
		errs = append(errs, err)
		for _, name := range nonEmptyLines(res.Stdout) {
			if name == e.LeaseBucket() || name == e.lockBucket() {
				continue
			}
			if strings.HasPrefix(name, e.marker()) {
				errs = append(errs, e.deleteBucket(ctx, name))
			}
		}

		if slices.Contains(e.cfg.extraAPIs, "bigqueryconnection.googleapis.com") {
			url := fmt.Sprintf("https://bigqueryconnection.googleapis.com/v1/projects/%s/locations/us/connections?pageSize=1000", proj)
			var resp struct {
				Connections []struct {
					Name         string `json:"name"`
					FriendlyName string `json:"friendlyName"`
					Description  string `json:"description"`
				} `json:"connections"`
			}
			status, err := e.api(ctx, "GET", url, nil, &resp)
			if err != nil && status != 404 {
				errs = append(errs, fmt.Errorf("listing BigQuery connections in %s: %w", proj, err))
			} else {
				for _, conn := range resp.Connections {
					if strings.Contains(conn.FriendlyName, e.marker()) || strings.Contains(conn.Description, e.marker()) {
						delURL := "https://bigqueryconnection.googleapis.com/v1/" + conn.Name
						if _, err := e.api(ctx, "DELETE", delURL, nil, nil); err != nil {
							errs = append(errs, fmt.Errorf("deleting BigQuery connection %s: %w", conn.Name, err))
						}
					}
				}
			}
		}

		for _, m := range monitoredKinds {
			listed, err := e.listMonitoringFor(ctx, proj, m.url, m.field)
			errs = append(errs, err)
			for _, o := range e.ofRun(listed) {
				url := "https://monitoring.googleapis.com/v3/" + o.Name
				switch m.kind {
				case "MonitoringDashboard":
					url = "https://monitoring.googleapis.com/v1/" + o.Name
				case "MonitoringNotificationChannel":
					url += "?force=true"
				}
				_, err := e.api(ctx, "DELETE", url, nil, nil)
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// deleteBucket deletes a bucket and its objects, so that nothing of it can be restored.
func (e *Env) deleteBucket(ctx context.Context, name string) error {
	if _, err := e.gcloud(ctx, "storage", "buckets", "update", "gs://"+name, "--clear-soft-delete"); err != nil {
		return err
	}
	_, err := e.gcloud(ctx, "storage", "rm", "--recursive", "gs://"+name)
	return err
}

// DeleteClusters deletes the run's clusters and waits until they are gone.
func (e *Env) DeleteClusters(ctx context.Context, t *testing.T) error {
	var errs []error
	for _, c := range e.AllClusters() {
		// GKE refuses to delete a cluster that it still creates. Try until it accepts.
		err := Poll(ctx, t, "GKE to accept the deletion of "+c.Name, 30*time.Minute, 30*time.Second, func() (bool, string, error) {
			status, err := e.clusterStatus(ctx, c)
			if err != nil {
				return false, "", err
			}
			if status == "" || status == "STOPPING" {
				return true, "deleting or gone", nil
			}
			if _, err := e.gcloud(ctx, "container", "clusters", "delete", c.Name, "--project="+c.Project, "--location="+c.Region, "--quiet", "--async"); err != nil {
				return false, "GKE refused: " + lastLines(err.Error(), 1), nil
			}
			return true, "deletion started", nil
		})
		errs = append(errs, err)
	}
	for _, c := range e.AllClusters() {
		err := Poll(ctx, t, "cluster "+c.Name+" to be gone", 40*time.Minute, 20*time.Second, func() (bool, string, error) {
			status, err := e.clusterStatus(ctx, c)
			if err != nil {
				return false, "", err
			}
			return status == "", "status " + status, nil
		})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// ownAccountsFor returns the service accounts of this run for a specific project.
func (e *Env) ownAccountsFor(project string) []string {
	domain := "@" + project + ".iam.gserviceaccount.com"
	accounts := []string{leaseControllerGSA + domain, syncerGSA + domain}
	for _, c := range e.AllClusters() {
		if c.Project == project {
			accounts = append(accounts, c.GSA)
		}
	}
	return accounts
}

// ownAccounts are the service accounts of this run in the primary project.
func (e *Env) ownAccounts() []string {
	return e.ownAccountsFor(e.cfg.project)
}

// deleteNetworking deletes VPCs, subnets, routers, VPN gateways/tunnels, and firewall rules created by this run.
// Subnets are deleted before firewalls and VPCs in a retry loop to handle org-managed firewall rules cleanly.
func (e *Env) deleteNetworking(ctx context.Context, project string) error {
	var errs []error

	// 1. Delete VPN tunnels
	if res, err := e.gcloud(ctx, "compute", "vpn-tunnels", "list", "--project="+project, "--format=value(name,region.basename())"); err == nil {
		for _, line := range nonEmptyLines(res.Stdout) {
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.Contains(fields[0], e.marker()) {
				_, err := e.gcloud(ctx, "compute", "vpn-tunnels", "delete", fields[0], "--region="+fields[1], "--project="+project, "--quiet")
				errs = append(errs, err)
			}
		}
	}

	// 2. Delete VPN gateways
	if res, err := e.gcloud(ctx, "compute", "vpn-gateways", "list", "--project="+project, "--format=value(name,region.basename())"); err == nil {
		for _, line := range nonEmptyLines(res.Stdout) {
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.Contains(fields[0], e.marker()) {
				_, err := e.gcloud(ctx, "compute", "vpn-gateways", "delete", fields[0], "--region="+fields[1], "--project="+project, "--quiet")
				errs = append(errs, err)
			}
		}
	}

	// 3. Delete Cloud Routers
	if res, err := e.gcloud(ctx, "compute", "routers", "list", "--project="+project, "--format=value(name,region.basename())"); err == nil {
		for _, line := range nonEmptyLines(res.Stdout) {
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.Contains(fields[0], e.marker()) {
				_, err := e.gcloud(ctx, "compute", "routers", "delete", fields[0], "--region="+fields[1], "--project="+project, "--quiet")
				errs = append(errs, err)
			}
		}
	}

	// 4. Retry loop to delete subnets before firewalls and VPCs cleanly
	retryLimit := 5
	for attempt := 1; attempt <= retryLimit; attempt++ {
		// Discover run VPC networks in this project
		runVPCs := map[string]bool{}
		if res, err := e.gcloud(ctx, "compute", "networks", "list", "--project="+project, "--format=value(name)"); err == nil {
			for _, name := range nonEmptyLines(res.Stdout) {
				if strings.Contains(name, e.marker()) {
					runVPCs[name] = true
				}
			}
		}

		// Subnets first
		if res, err := e.gcloud(ctx, "compute", "networks", "subnets", "list", "--project="+project, "--format=value(name,region.basename(),network.basename())"); err == nil {
			for _, line := range nonEmptyLines(res.Stdout) {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					name := fields[0]
					region := fields[1]
					net := ""
					if len(fields) >= 3 {
						net = fields[2]
					}
					if strings.Contains(name, e.marker()) || runVPCs[net] {
						_, _ = e.gcloud(ctx, "compute", "networks", "subnets", "delete", name, "--region="+region, "--project="+project, "--quiet")
					}
				}
			}
		}

		// Firewall rules next: delete every rule whose network matches the run's VPC or whose name matches the marker
		if res, err := e.gcloud(ctx, "compute", "firewall-rules", "list", "--project="+project, "--format=value(name,network.basename())"); err == nil {
			for _, line := range nonEmptyLines(res.Stdout) {
				fields := strings.Fields(line)
				if len(fields) >= 1 {
					name := fields[0]
					net := ""
					if len(fields) >= 2 {
						net = fields[1]
					}
					if strings.Contains(name, e.marker()) || runVPCs[net] {
						_, _ = e.gcloud(ctx, "compute", "firewall-rules", "delete", name, "--project="+project, "--quiet")
					}
				}
			}
		}

		// VPC networks last
		var remainingVPCs []string
		for name := range runVPCs {
			if _, err := e.gcloud(ctx, "compute", "networks", "delete", name, "--project="+project, "--quiet"); err != nil {
				remainingVPCs = append(remainingVPCs, name)
			}
		}

		if len(remainingVPCs) == 0 {
			break
		}
		if attempt < retryLimit {
			time.Sleep(3 * time.Second)
		} else {
			errs = append(errs, fmt.Errorf("project %s: failed to delete VPC networks: %s", project, strings.Join(remainingVPCs, ", ")))
		}
	}

	return errors.Join(errs...)
}

// DeleteProjectResources deletes what the run created in all participating projects outside the clusters.
// Every part is tried, whatever the result of the parts before it.
func (e *Env) DeleteProjectResources(ctx context.Context) error {
	var errs []error

	var allAccounts []string
	for _, p := range e.Projects() {
		allAccounts = append(allAccounts, e.ownAccountsFor(p)...)
	}

	// First pass: remove IAM bindings for all run accounts from all participating projects
	for _, project := range e.Projects() {
		res, err := e.gcloudCommand(ctx, command{
			name:       "gcloud",
			args:       []string{"projects", "get-iam-policy", project, "--format=json"},
			omitOutput: true,
		})
		errs = append(errs, err)
		var policy struct {
			Bindings []struct {
				Role    string   `json:"role"`
				Members []string `json:"members"`
			} `json:"bindings"`
		}
		if err == nil {
			errs = append(errs, json.Unmarshal([]byte(res.Stdout), &policy))
		}
		for _, b := range policy.Bindings {
			for _, member := range b.Members {
				for _, account := range allAccounts {
					if member == "serviceAccount:"+account || strings.HasPrefix(member, "deleted:serviceAccount:"+account+"?") {
						errs = append(errs, e.gcloudIAM(ctx, "projects", "remove-iam-policy-binding", project,
							"--member="+member, "--role="+b.Role, "--condition=None"))
					}
				}
			}
		}
	}

	// Second pass: delete each project's service accounts and networking
	for _, project := range e.Projects() {
		pFlag := "--project=" + project
		existing, err := e.serviceAccounts(ctx, project)
		errs = append(errs, err)
		for _, account := range e.ownAccountsFor(project) {
			if !existing[account] {
				continue
			}
			_, err := e.gcloud(ctx, "iam", "service-accounts", "delete", account, pFlag, "--quiet")
			errs = append(errs, err)
		}

		errs = append(errs, e.deleteNetworking(ctx, project))
	}

	if exists, err := e.bucketExists(ctx, e.LeaseBucket()); err != nil {
		errs = append(errs, err)
	} else if exists {
		errs = append(errs, e.deleteBucket(ctx, e.LeaseBucket()))
	}

	location := "--location=" + registryLocation
	if _, err := e.gcloud(ctx, "artifacts", "repositories", "describe", e.registryRepo(), "--project="+e.cfg.project, location, "--format=value(name)"); err == nil {
		_, err := e.gcloud(ctx, "artifacts", "repositories", "delete", e.registryRepo(), "--project="+e.cfg.project, location, "--quiet")
		errs = append(errs, err)
	}

	// Image names that a failed push left in the local Docker daemon.
	res, err := e.sh.run(ctx, command{name: "docker", args: []string{"image", "ls", "--format={{.Repository}}:{{.Tag}}"}, omitOutput: true})
	errs = append(errs, err)
	var images []string
	for _, image := range nonEmptyLines(res.Stdout) {
		if strings.HasPrefix(image, e.imagePrefix()) {
			images = append(images, image)
		}
	}
	if len(images) > 0 {
		_, err := e.sh.run(ctx, command{name: "docker", args: append([]string{"image", "rm"}, images...)})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// bucketExists reports whether a bucket of that name exists.
func (e *Env) bucketExists(ctx context.Context, name string) (bool, error) {
	status, err := e.api(ctx, "GET", "https://storage.googleapis.com/storage/v1/b/"+name+"?fields=name", nil, nil)
	if status == 404 {
		return false, nil
	}
	return err == nil, err
}

// ReleaseLock gives the project back to other runs. It is the last thing a run deletes.
func (e *Env) ReleaseLock(ctx context.Context) error {
	owner, err := e.lockOwner(ctx)
	if err != nil {
		return err
	}
	if owner != e.cfg.runID {
		return nil
	}
	if err := e.deleteBucket(ctx, e.lockBucket()); err != nil {
		return err
	}
	e.ownsLock = false
	return nil
}

// CheckNoTrace compares each participating project with its state from before the run.
func (e *Env) CheckNoTrace(ctx context.Context, t *testing.T) error {
	var allProblems []string
	for _, proj := range e.Projects() {
		after, err := e.readProjectStateFor(ctx, proj)
		if err != nil {
			return err
		}
		problems := e.leftoversFor(after, proj)

		before, err := e.loadState(proj)
		if err != nil {
			return err
		}
		if before == nil {
			t.Logf("the state of project %s before the run is not on record; checked for the run's names only", proj)
		} else {
			differences, notes := compareStates(before, after)
			for _, note := range notes {
				t.Logf("[%s] not undone: %s", proj, note)
			}
			for _, d := range differences {
				problems = append(problems, fmt.Sprintf("[%s] %s", proj, d))
			}
			t.Logf("project %s: compared %d kinds of resources and %d IAM grants with the state of %s",
				proj, len(after.Resources), len(after.Bindings), before.TakenAt.Format(time.RFC3339))
		}
		allProblems = append(allProblems, problems...)
	}
	if len(allProblems) > 0 {
		return fmt.Errorf("the run left the project(s) changed:\n  %s", strings.Join(allProblems, "\n  "))
	}
	return nil
}

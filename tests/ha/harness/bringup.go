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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ErrBusy reports that another HA run is using the project.
var ErrBusy = errors.New("the project is in use by another HA run")

// requiredAPIs are the Google APIs that the HA commands and the test resources need.
var requiredAPIs = []string{
	"artifactregistry.googleapis.com",
	"cloudresourcemanager.googleapis.com",
	"compute.googleapis.com",
	"container.googleapis.com",
	"iam.googleapis.com",
	"iamcredentials.googleapis.com",
	"logging.googleapis.com",
	"monitoring.googleapis.com",
	"pubsub.googleapis.com",
	"storage.googleapis.com",
}

// managerRoles are the IAM roles that Config Connector gets in the project.
var managerRoles = []string{
	"roles/monitoring.editor",
	"roles/pubsub.admin",
	"roles/storage.admin",
	"roles/compute.networkAdmin",
}

// componentImages are the Config Connector images that the operator deploys.
var componentImages = []string{
	"controller",
	"deletiondefender",
	"krmsyncer",
	"multiclusterlease",
	"operator",
	"recorder",
	"unmanageddetector",
	"webhook",
}

// lockOwner reads who holds the project's lock.
func (e *Env) lockOwner(ctx context.Context) (string, error) {
	var metadata struct {
		Labels map[string]string `json:"labels"`
	}
	status, err := e.api(ctx, "GET", "https://storage.googleapis.com/storage/v1/b/"+e.lockBucket()+"?fields=labels", nil, &metadata)
	switch {
	case status == 404:
		return "", nil
	case err != nil:
		return "", fmt.Errorf("reading the lock gs://%s: %w", e.lockBucket(), err)
	default:
		return metadata.Labels["run"], nil
	}
}

// CreateBucket creates a bucket with uniform bucket-level access, public access prevention,
// and soft delete turned off so that teardown can delete it for good.
func (e *Env) CreateBucket(ctx context.Context, name string) (existed bool, err error) {
	body := map[string]any{
		"name":     name,
		"location": "US",
		"labels":   map[string]string{"purpose": purposeLabel, "run": e.cfg.runID},
		"iamConfiguration": map[string]any{
			"uniformBucketLevelAccess": map[string]any{"enabled": true},
			"publicAccessPrevention":   "enforced",
		},
		"softDeletePolicy": map[string]any{"retentionDurationSeconds": "0"},
	}
	status, err := e.api(ctx, "POST", "https://storage.googleapis.com/storage/v1/b?project="+e.cfg.project, body, nil)
	if status == 409 {
		return true, nil
	}
	return false, err
}

// Preflight checks that the run can start, records the state of the participating project(s) and takes the
// project lock. It returns ErrBusy when another HA run uses the project.
func (e *Env) Preflight(ctx context.Context, t *testing.T) error {
	tools := []string{"gcloud", "kubectl", "gke-gcloud-auth-plugin", "docker"}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s is not installed: %w", tool, err)
		}
	}

	apisToCheck := append([]string{}, requiredAPIs...)
	apisToCheck = append(apisToCheck, e.cfg.extraAPIs...)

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

		res, err = e.gcloud(ctx, "services", "list", "--enabled", "--project="+proj, "--format=value(config.name)")
		if err != nil {
			return err
		}
		enabled := toSet(nonEmptyLines(res.Stdout))
		var missing []string
		for _, api := range apisToCheck {
			if !enabled[api] {
				missing = append(missing, api)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("these APIs are not enabled in %s: %s. The run does not enable APIs; enable them, or use another project", proj, strings.Join(missing, ", "))
		}
	}

	owner, err := e.lockOwner(ctx)
	if err != nil {
		return err
	}
	switch owner {
	case e.cfg.runID:
		e.ownsLock = true
		t.Logf("continuing run %s: it holds the lock gs://%s", e.cfg.runID, e.lockBucket())
		return nil
	case "":
	default:
		return fmt.Errorf("%w: run %s holds the lock gs://%s", ErrBusy, owner, e.lockBucket())
	}

	for _, proj := range e.Projects() {
		res, err := e.gcloud(ctx, "container", "clusters", "list", "--project="+proj, "--format=value(name)")
		if err != nil {
			return err
		}
		var clusters []string
		for _, name := range nonEmptyLines(res.Stdout) {
			if strings.HasPrefix(name, "kcc-ha-") {
				clusters = append(clusters, name)
			}
		}
		if len(clusters) > 0 {
			return fmt.Errorf("%w: clusters of another HA run exist in %s: %s", ErrBusy, proj, strings.Join(clusters, ", "))
		}

		accounts, err := e.serviceAccounts(ctx, proj)
		if err != nil {
			return err
		}
		for _, account := range e.ownAccountsFor(proj) {
			if accounts[account] {
				return fmt.Errorf("%w: the service account %s exists; `ha setup` creates it, so an HA group is set up in %s", ErrBusy, account, proj)
			}
		}

		state, err := e.readProjectStateFor(ctx, proj)
		if err != nil {
			return err
		}
		if err := e.saveState(state, proj); err != nil {
			return err
		}
	}

	existed, err := e.CreateBucket(ctx, e.lockBucket())
	if err != nil {
		return fmt.Errorf("taking the lock gs://%s: %w", e.lockBucket(), err)
	}
	if existed {
		return fmt.Errorf("%w: another run took the lock gs://%s a moment ago", ErrBusy, e.lockBucket())
	}
	e.ownsLock = true
	t.Logf("took the lock gs://%s", e.lockBucket())
	return nil
}

// CreateRegistry creates the run's image repository and lets the clusters' nodes pull from it.
func (e *Env) CreateRegistry(ctx context.Context) error {
	project := "--project=" + e.cfg.project
	location := "--location=" + registryLocation
	if _, err := e.gcloud(ctx, "artifacts", "repositories", "describe", e.registryRepo(), project, location, "--format=value(name)"); err != nil {
		if _, err := e.gcloud(ctx, "artifacts", "repositories", "create", e.registryRepo(), project, location,
			"--repository-format=docker",
			"--description=temporary: Config Connector HA end-to-end run "+e.cfg.runID,
			"--labels="+e.labels()); err != nil {
			return err
		}
	}
	for _, proj := range e.Projects() {
		pNum := e.ProjectNumberFor(proj)
		if pNum != "" {
			if err := e.gcloudIAM(ctx, "artifacts", "repositories", "add-iam-policy-binding", e.registryRepo(), project, location,
				"--member=serviceAccount:"+pNum+"-compute@developer.gserviceaccount.com",
				"--role=roles/artifactregistry.reader"); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateNetworking creates the network infrastructure (custom VPCs, subnets, routers, VPN gateways/tunnels, firewall rules)
// for the run if the configured topology requires it.
func (e *Env) CreateNetworking(ctx context.Context) error {
	switch e.cfg.networkTopology {
	case TopologyDefault:
		return nil

	case TopologyUnpeeredVPCs:
		for _, c := range e.clusters {
			netName := fmt.Sprintf("kcc-ha-%s-net-%s", e.cfg.runID, c.Key)
			subName := fmt.Sprintf("kcc-ha-%s-sub-%s", e.cfg.runID, c.Key)
			cidr := "10.10.0.0/20"
			if c.Key == "b" {
				cidr = "10.20.0.0/20"
			}
			if _, err := e.gcloud(ctx, "compute", "networks", "create", netName,
				"--project="+c.Project, "--subnet-mode=custom"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "networks", "subnets", "create", subName,
				"--project="+c.Project, "--network="+netName, "--region="+c.Region, "--range="+cidr,
				"--enable-private-ip-google-access"); err != nil {
				return err
			}
			fwName := fmt.Sprintf("kcc-ha-%s-allow-internal-%s", e.cfg.runID, c.Key)
			if _, err := e.gcloud(ctx, "compute", "firewall-rules", "create", fwName,
				"--project="+c.Project, "--network="+netName, "--allow=tcp,udp,icmp", "--source-ranges=10.0.0.0/8"); err != nil {
				return err
			}
		}
		return nil

	case TopologySharedVPC:
		netName := fmt.Sprintf("kcc-ha-%s-net-shared", e.cfg.runID)
		subName := fmt.Sprintf("kcc-ha-%s-sub-shared", e.cfg.runID)
		if _, err := e.gcloud(ctx, "compute", "networks", "create", netName,
			"--project="+e.cfg.project, "--subnet-mode=custom"); err != nil {
			return err
		}
		for _, region := range []string{e.cfg.regions[0], e.cfg.regions[1]} {
			regSub := fmt.Sprintf("%s-%s", subName, region)
			cidr := "10.10.0.0/20"
			if region == e.cfg.regions[1] {
				cidr = "10.20.0.0/20"
			}
			if _, err := e.gcloud(ctx, "compute", "networks", "subnets", "create", regSub,
				"--project="+e.cfg.project, "--network="+netName, "--region="+region, "--range="+cidr,
				"--enable-private-ip-google-access"); err != nil {
				return err
			}
		}
		// Dedicated subnet for hub in regions[0] to avoid concurrent secondary range races with cluster a
		hubSub := fmt.Sprintf("%s-hub", subName)
		if _, err := e.gcloud(ctx, "compute", "networks", "subnets", "create", hubSub,
			"--project="+e.cfg.project, "--network="+netName, "--region="+e.cfg.regions[0], "--range=10.30.0.0/20",
			"--enable-private-ip-google-access"); err != nil {
			return err
		}
		fwName := fmt.Sprintf("kcc-ha-%s-allow-internal", e.cfg.runID)
		if _, err := e.gcloud(ctx, "compute", "firewall-rules", "create", fwName,
			"--project="+e.cfg.project, "--network="+netName, "--allow=tcp,udp,icmp", "--source-ranges=10.0.0.0/8"); err != nil {
			return err
		}
		return nil

	case TopologyCloudHAVPN:
		netA := fmt.Sprintf("kcc-ha-%s-net-a", e.cfg.runID)
		netB := fmt.Sprintf("kcc-ha-%s-net-b", e.cfg.runID)
		subA := fmt.Sprintf("kcc-ha-%s-sub-a", e.cfg.runID)
		subB := fmt.Sprintf("kcc-ha-%s-sub-b", e.cfg.runID)
		rA := fmt.Sprintf("kcc-ha-%s-router-a", e.cfg.runID)
		rB := fmt.Sprintf("kcc-ha-%s-router-b", e.cfg.runID)
		gwA := fmt.Sprintf("kcc-ha-%s-gw-a", e.cfg.runID)
		gwB := fmt.Sprintf("kcc-ha-%s-gw-b", e.cfg.runID)
		regionA := e.cfg.regions[0]
		regionB := e.cfg.regions[1]

		for _, item := range []struct {
			net, sub, region, cidr, secRange, router, gw string
			asn                                          string
		}{
			{netA, subA, regionA, "10.10.0.0/20", "--secondary-range=pods=10.100.0.0/16,services=10.101.0.0/20", rA, gwA, "65001"},
			{netB, subB, regionB, "10.20.0.0/20", "--secondary-range=pods=10.200.0.0/16,services=10.201.0.0/20", rB, gwB, "65002"},
		} {
			if _, err := e.gcloud(ctx, "compute", "networks", "create", item.net,
				"--project="+e.cfg.project, "--subnet-mode=custom", "--bgp-routing-mode=GLOBAL"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "networks", "subnets", "create", item.sub,
				"--project="+e.cfg.project, "--network="+item.net, "--region="+item.region, "--range="+item.cidr,
				item.secRange, "--enable-private-ip-google-access"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "routers", "create", item.router,
				"--project="+e.cfg.project, "--network="+item.net, "--region="+item.region, "--asn="+item.asn); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "vpn-gateways", "create", item.gw,
				"--project="+e.cfg.project, "--network="+item.net, "--region="+item.region); err != nil {
				return err
			}
			fw := fmt.Sprintf("kcc-ha-%s-allow-%s", e.cfg.runID, item.net)
			if _, err := e.gcloud(ctx, "compute", "firewall-rules", "create", fw,
				"--project="+e.cfg.project, "--network="+item.net, "--allow=tcp,udp,icmp", "--source-ranges=10.0.0.0/8"); err != nil {
				return err
			}
		}

		sharedSecret := fmt.Sprintf("kcc-ha-secret-%s", e.cfg.runID)
		// Connect 2 Cloud HA VPN gateways with 4 IKEv2 tunnels over BGP
		for i := 0; i < 2; i++ {
			tunAtoB := fmt.Sprintf("kcc-ha-%s-tun-a%d", e.cfg.runID, i)
			tunBtoA := fmt.Sprintf("kcc-ha-%s-tun-b%d", e.cfg.runID, i)
			peerGWForA := fmt.Sprintf("projects/%s/regions/%s/vpnGateways/%s", e.cfg.project, regionB, gwB)
			peerGWForB := fmt.Sprintf("projects/%s/regions/%s/vpnGateways/%s", e.cfg.project, regionA, gwA)
			if _, err := e.gcloud(ctx, "compute", "vpn-tunnels", "create", tunAtoB,
				"--project="+e.cfg.project, "--region="+regionA, "--vpn-gateway="+gwA, "--interface="+fmt.Sprint(i),
				"--peer-gcp-gateway="+peerGWForA, "--router="+rA, "--shared-secret="+sharedSecret, "--ike-version=2"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "vpn-tunnels", "create", tunBtoA,
				"--project="+e.cfg.project, "--region="+regionB, "--vpn-gateway="+gwB, "--interface="+fmt.Sprint(i),
				"--peer-gcp-gateway="+peerGWForB, "--router="+rB, "--shared-secret="+sharedSecret, "--ike-version=2"); err != nil {
				return err
			}

			ifA := fmt.Sprintf("kcc-ha-%s-if-a%d", e.cfg.runID, i)
			ifB := fmt.Sprintf("kcc-ha-%s-if-b%d", e.cfg.runID, i)
			ipA := fmt.Sprintf("169.254.%d.1", i)
			ipB := fmt.Sprintf("169.254.%d.2", i)

			if _, err := e.gcloud(ctx, "compute", "routers", "add-interface", rA,
				"--project="+e.cfg.project, "--region="+regionA, "--interface-name="+ifA,
				"--vpn-tunnel="+tunAtoB, "--ip-address="+ipA, "--mask-length=30"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "routers", "add-interface", rB,
				"--project="+e.cfg.project, "--region="+regionB, "--interface-name="+ifB,
				"--vpn-tunnel="+tunBtoA, "--ip-address="+ipB, "--mask-length=30"); err != nil {
				return err
			}

			peerA := fmt.Sprintf("kcc-ha-%s-peer-a%d", e.cfg.runID, i)
			peerB := fmt.Sprintf("kcc-ha-%s-peer-b%d", e.cfg.runID, i)

			if _, err := e.gcloud(ctx, "compute", "routers", "add-bgp-peer", rA,
				"--project="+e.cfg.project, "--region="+regionA, "--interface-name="+ifA,
				"--peer-name="+peerA, "--peer-ip-address="+ipB, "--peer-asn=65002",
				"--advertisement-mode=DEFAULT"); err != nil {
				return err
			}
			if _, err := e.gcloud(ctx, "compute", "routers", "add-bgp-peer", rB,
				"--project="+e.cfg.project, "--region="+regionB, "--interface-name="+ifB,
				"--peer-name="+peerB, "--peer-ip-address="+ipA, "--peer-asn=65001",
				"--advertisement-mode=DEFAULT"); err != nil {
				return err
			}
		}

		// Wait for all 4 tunnels to be ESTABLISHED and BGP sessions to be UP
		allTuns := []struct {
			name, region string
		}{
			{fmt.Sprintf("kcc-ha-%s-tun-a0", e.cfg.runID), regionA},
			{fmt.Sprintf("kcc-ha-%s-tun-a1", e.cfg.runID), regionA},
			{fmt.Sprintf("kcc-ha-%s-tun-b0", e.cfg.runID), regionB},
			{fmt.Sprintf("kcc-ha-%s-tun-b1", e.cfg.runID), regionB},
		}

		return Poll(ctx, nil, "Cloud HA VPN tunnels ESTABLISHED and BGP UP", 10*time.Minute, 10*time.Second, func() (bool, string, error) {
			for _, tun := range allTuns {
				res, err := e.gcloud(ctx, "compute", "vpn-tunnels", "describe", tun.name, "--region="+tun.region, "--project="+e.cfg.project, "--format=value(status)")
				if err != nil {
					return false, "", err
				}
				status := strings.TrimSpace(res.Stdout)
				if status != "ESTABLISHED" {
					return false, fmt.Sprintf("tunnel %s status is %s", tun.name, status), nil
				}
			}

			for _, r := range []struct {
				name, region string
			}{
				{rA, regionA},
				{rB, regionB},
			} {
				res, err := e.gcloud(ctx, "compute", "routers", "get-status", r.name, "--region="+r.region, "--project="+e.cfg.project, "--format=json")
				if err != nil {
					return false, "", err
				}
				statuses, _, err := parseRouterBGPStatus([]byte(res.Stdout))
				if err != nil {
					return false, "", fmt.Errorf("parsing router status: %w", err)
				}
				if len(statuses) < 2 {
					return false, fmt.Sprintf("router %s has %d BGP peers reported", r.name, len(statuses)), nil
				}
				for _, st := range statuses {
					if !strings.EqualFold(st, "up") {
						return false, fmt.Sprintf("router %s peer status is %s", r.name, st), nil
					}
				}
			}
			return true, "all tunnels ESTABLISHED and BGP UP", nil
		})
	}
	return nil
}

type routerStatusJSON struct {
	Result struct {
		BgpPeerStatus []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"bgpPeerStatus"`
		BestRoutesForRouter []struct {
			DestRange string `json:"destRange"`
		} `json:"bestRoutesForRouter"`
	} `json:"result"`
}

// parseRouterBGPStatus extracts BGP peer statuses and best route destination ranges from gcloud compute routers get-status --format=json output.
func parseRouterBGPStatus(data []byte) ([]string, []string, error) {
	var parsed routerStatusJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, nil, err
	}
	var statuses []string
	for _, p := range parsed.Result.BgpPeerStatus {
		statuses = append(statuses, p.Status)
	}
	var routes []string
	for _, r := range parsed.Result.BestRoutesForRouter {
		routes = append(routes, r.DestRange)
	}
	return statuses, routes, nil
}

// StartClusters asks GKE to create the clusters and does not wait for them.
func (e *Env) StartClusters(ctx context.Context) error {
	for _, c := range e.AllClusters() {
		if status, err := e.clusterStatus(ctx, c); err != nil {
			return err
		} else if status != "" {
			continue
		}

		args := []string{
			"container", "clusters", "create", c.Name,
			"--project=" + c.Project,
			"--location=" + c.Region,
			"--num-nodes=1",
			"--machine-type=e2-standard-4",
			"--disk-type=pd-balanced",
			"--disk-size=50",
			"--workload-pool=" + c.Project + ".svc.id.goog",
			"--release-channel=regular",
			"--logging=NONE",
			"--monitoring=NONE",
			"--no-enable-managed-prometheus",
			"--labels=" + e.labels(),
			"--async",
		}

		switch e.cfg.networkTopology {
		case TopologyDefault:
			args = append(args, "--network=default", "--enable-ip-alias")
		case TopologyUnpeeredVPCs:
			net := fmt.Sprintf("kcc-ha-%s-net-%s", e.cfg.runID, c.Key)
			sub := fmt.Sprintf("kcc-ha-%s-sub-%s", e.cfg.runID, c.Key)
			args = append(args, "--network="+net, "--subnetwork="+sub, "--enable-ip-alias")
		case TopologySharedVPC:
			net := fmt.Sprintf("kcc-ha-%s-net-shared", e.cfg.runID)
			sub := fmt.Sprintf("kcc-ha-%s-sub-shared-%s", e.cfg.runID, c.Region)
			if c.Key == "hub" {
				sub = fmt.Sprintf("kcc-ha-%s-sub-shared-hub", e.cfg.runID)
			}
			args = append(args, "--network="+net, "--subnetwork="+sub, "--enable-ip-alias")
		case TopologyCloudHAVPN:
			net := fmt.Sprintf("kcc-ha-%s-net-%s", e.cfg.runID, c.Key)
			sub := fmt.Sprintf("kcc-ha-%s-sub-%s", e.cfg.runID, c.Key)
			args = append(args, "--network="+net, "--subnetwork="+sub, "--enable-ip-alias")
		}

		if e.cfg.privateClusters && c.Key != "hub" {
			args = append(args, "--enable-private-nodes", "--enable-private-endpoint", "--enable-dns-access")
			cidr := "172.16.0.0/28"
			if c.Key == "b" {
				cidr = "172.16.1.0/28"
			}
			args = append(args, "--master-ipv4-cidr="+cidr)
			if e.cfg.networkTopology == TopologyCloudHAVPN {
				args = append(args,
					"--cluster-secondary-range-name=pods",
					"--services-secondary-range-name=services",
					"--enable-master-global-access",
					"--enable-master-authorized-networks",
					"--master-authorized-networks=10.10.0.0/20,10.20.0.0/20,10.100.0.0/16,10.101.0.0/20,10.200.0.0/16,10.201.0.0/20,172.16.0.0/12")
			} else if e.cfg.networkTopology == TopologySharedVPC {
				args = append(args,
					"--enable-master-global-access",
					"--enable-master-authorized-networks",
					"--master-authorized-networks=10.0.0.0/8,172.16.0.0/12")
			}
		}

		if _, err := e.gcloud(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

// clusterStatus returns GKE's status of a cluster, or "" when the cluster does not exist.
func (e *Env) clusterStatus(ctx context.Context, c *Cluster) (string, error) {
	res, err := e.gcloud(ctx, "container", "clusters", "list", "--project="+c.Project, "--filter=name="+c.Name, "--format=value(status)")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// WaitForClusters waits until all clusters run and writes their credentials to the run's kubeconfig.
func (e *Env) WaitForClusters(ctx context.Context, t *testing.T) error {
	for _, c := range e.AllClusters() {
		err := Poll(ctx, t, "cluster "+c.Name, 40*time.Minute, 20*time.Second, func() (bool, string, error) {
			status, err := e.clusterStatus(ctx, c)
			if err != nil {
				return false, "", err
			}
			switch status {
			case "RUNNING":
				return true, status, nil
			case "ERROR", "DEGRADED":
				return false, status, fmt.Errorf("cluster %s is %s", c.Name, status)
			case "":
				return false, "not found", nil
			}
			return false, status, nil
		})
		if err != nil {
			return err
		}
	}
	return e.getCredentials(ctx)
}

// getCredentials writes the credentials of the clusters that run to the run's kubeconfig.
func (e *Env) getCredentials(ctx context.Context) error {
	for _, c := range e.AllClusters() {
		status, err := e.clusterStatus(ctx, c)
		if err != nil {
			return err
		}
		if status != "RUNNING" {
			continue
		}
		getCredsArgs := []string{"container", "clusters", "get-credentials", c.Name, "--project=" + c.Project, "--location=" + c.Region}
		if e.cfg.privateClusters && c.Key != "hub" {
			getCredsArgs = append(getCredsArgs, "--dns-endpoint")
		}
		if _, err := e.gcloud(ctx, getCredsArgs...); err != nil {
			return err
		}
		// The first call fetches a token for the cluster. Make it here, one cluster after the
		// other, and not from the steps that work on both clusters at once.
		if _, err := e.kubectl(ctx, c, "get", "namespaces", "--request-timeout=30s"); err != nil {
			return err
		}
	}
	return nil
}

// serviceAccounts returns the emails of the project's service accounts.
func (e *Env) serviceAccounts(ctx context.Context, project ...string) (map[string]bool, error) {
	proj := e.cfg.project
	if len(project) > 0 && project[0] != "" {
		proj = project[0]
	}
	res, err := e.gcloud(ctx, "iam", "service-accounts", "list", "--project="+proj, "--format=value(email)")
	if err != nil {
		return nil, err
	}
	return toSet(nonEmptyLines(res.Stdout)), nil
}

// CreateIdentities creates one service account per cluster for Config Connector to run as.
func (e *Env) CreateIdentities(ctx context.Context) error {
	projectsToGrant := []string{e.cfg.project}
	if e.cfg.secondaryProject != "" {
		projectsToGrant = append(projectsToGrant, e.cfg.secondaryProject)
	}

	rolesToGrant := append(append([]string{}, managerRoles...), e.cfg.extraManagerRoles...)

	for _, c := range e.AllClusters() {
		project := "--project=" + c.Project
		existing, err := e.serviceAccounts(ctx, c.Project)
		if err != nil {
			return err
		}
		if !existing[c.GSA] {
			if _, err := e.gcloud(ctx, "iam", "service-accounts", "create", c.Name, project,
				"--display-name=temporary: Config Connector on "+c.Name,
				"--description=Config Connector HA end-to-end run "+e.cfg.runID+". Safe to delete."); err != nil {
				return err
			}
		}
		for _, proj := range projectsToGrant {
			for _, role := range rolesToGrant {
				if err := e.gcloudIAM(ctx, "projects", "add-iam-policy-binding", proj,
					"--member=serviceAccount:"+c.GSA, "--role="+role, "--condition=None"); err != nil {
					return err
				}
			}
		}
		if len(e.cfg.namespaces) > 0 {
			for _, ns := range e.cfg.namespaces {
				nsKSA := fmt.Sprintf("cnrm-controller-manager-%s", ns)
				if err := e.gcloudIAM(ctx, "iam", "service-accounts", "add-iam-policy-binding", c.GSA, project,
					"--role=roles/iam.workloadIdentityUser",
					fmt.Sprintf("--member=serviceAccount:%s.svc.id.goog[%s/%s]", c.Project, systemNamespace, nsKSA)); err != nil {
					return err
				}
			}
		} else {
			if err := e.gcloudIAM(ctx, "iam", "service-accounts", "add-iam-policy-binding", c.GSA, project,
				"--role=roles/iam.workloadIdentityUser",
				fmt.Sprintf("--member=serviceAccount:%s.svc.id.goog[%s/%s]", c.Project, systemNamespace, managerKSA)); err != nil {
				return err
			}
		}
	}
	return nil
}

var sidecarImagePattern = regexp.MustCompile(`image:\s*(\S+/prometheus-to-sd:\S+)`)

// sidecarImage returns the image of the metrics sidecar that the operator's manifests name.
// Config Connector does not build it, so the run copies it into its repository.
func (e *Env) sidecarImage() (string, error) {
	path := filepath.Join(e.cfg.repoRoot, "operator", "config", "channels", "cluster-workload-identity", "manager_sidecar_patch.yaml")
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	match := sidecarImagePattern.FindSubmatch(content)
	if match == nil {
		return "", fmt.Errorf("%s names no prometheus-to-sd image", path)
	}
	return string(match[1]), nil
}

// PublishImages builds the images of the commit under test and pushes them to the run's
// repository. With envPrebuiltImages it pushes images that are in the local Docker daemon.
func (e *Env) PublishImages(ctx context.Context, t *testing.T) error {
	docker := func(timeout time.Duration, args ...string) error {
		_, err := e.sh.run(ctx, command{name: "docker", args: args, timeout: timeout})
		return err
	}

	if e.cfg.prebuiltImages == "" {
		args := []string{"-u", "DOCKER_CONFIG"}
		if own, ok := os.LookupEnv("DOCKER_CONFIG"); ok {
			args = []string{"DOCKER_CONFIG=" + own}
		}
		build := command{
			name:       "env",
			args:       append(args, "IMAGE_PREFIX="+e.imagePrefix(), "IMAGE_TAG="+e.cfg.version, filepath.Join(e.cfg.repoRoot, "dev", "tasks", "build-images")),
			timeout:    2 * time.Hour,
			omitOutput: true,
		}
		start := time.Now()
		res, err := e.sh.run(ctx, build)
		e.WriteArtifact(t, "build-images.log", res.Stdout+res.Stderr)
		if err != nil {
			return err
		}
		t.Logf("built the images in %s", time.Since(start).Round(time.Second))
	} else {
		for _, name := range componentImages {
			if err := docker(time.Minute, "tag", e.cfg.prebuiltImages+name+":"+e.cfg.version, e.Image(name)); err != nil {
				return err
			}
		}
	}
	pushed := make([]string, 0, len(componentImages)+1)
	for _, name := range componentImages {
		pushed = append(pushed, e.Image(name))
	}

	sidecar, err := e.sidecarImage()
	if err != nil {
		return err
	}
	sidecarCopy := e.imagePrefix() + sidecar[strings.LastIndex(sidecar, "/")+1:]
	hadSidecar := docker(time.Minute, "image", "inspect", "--format={{.Id}}", sidecar) == nil
	if !hadSidecar {
		if err := docker(10*time.Minute, "pull", "--quiet", sidecar); err != nil {
			return err
		}
	}
	if err := docker(time.Minute, "tag", sidecar, sidecarCopy); err != nil {
		return err
	}
	pushed = append(pushed, sidecarCopy)

	token, err := e.freshAccessToken(ctx)
	if err != nil {
		return err
	}
	login := command{name: "docker", args: []string{"login", "--username=oauth2accesstoken", "--password-stdin", "https://" + registryHost}, stdin: token, omitOutput: true}
	if _, err := e.sh.run(ctx, login); err != nil {
		return err
	}
	start := time.Now()
	for _, image := range pushed {
		if err := docker(20*time.Minute, "push", "--quiet", image); err != nil {
			return err
		}
	}
	t.Logf("pushed %d images to %s in %s", len(pushed), e.imagePrefix(), time.Since(start).Round(time.Second))
	if err := docker(time.Minute, "logout", "https://"+registryHost); err != nil {
		return err
	}

	// The pushed names are only needed in the repository. Remove them from the local daemon.
	if err := docker(5*time.Minute, append([]string{"image", "rm"}, pushed...)...); err != nil {
		return err
	}
	if !hadSidecar {
		return docker(time.Minute, "image", "rm", sidecar)
	}
	return nil
}

// RenderOperator returns the operator's manifest with the run's operator image and
// --image-prefix flag. It builds from operator/config/default on a temporary copy so the
// checkout stays clean.
func (e *Env) RenderOperator(ctx context.Context) (string, error) {
	dir := filepath.Join(e.workDir, "operator-config")
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(e.cfg.repoRoot, "operator", "config"))); err != nil {
		return "", err
	}
	template, err := os.ReadFile(filepath.Join(dir, "manager", "manager_image_patch_template.yaml"))
	if err != nil {
		return "", err
	}
	patch := strings.ReplaceAll(string(template), "IMAGE_URL", e.Image("operator"))
	if err := os.WriteFile(filepath.Join(dir, "manager", "manager_image_patch.yaml"), []byte(patch), 0o644); err != nil {
		return "", err
	}

	overlayDir := filepath.Join(dir, "ha-overlay")
	if err := os.MkdirAll(overlayDir, 0o755); err != nil {
		return "", err
	}
	overlay := fmt.Sprintf(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- ../default
patches:
- target:
    kind: StatefulSet
    name: configconnector-operator
  patch: |-
    - op: add
      path: /spec/template/spec/containers/0/args/-
      value: --image-prefix=%s
`, e.imagePrefix())
	if err := os.WriteFile(filepath.Join(overlayDir, "kustomization.yaml"), []byte(overlay), 0o644); err != nil {
		return "", err
	}

	res, err := e.sh.run(ctx, command{name: "kubectl", args: []string{"kustomize", overlayDir}, omitOutput: true})
	if err != nil {
		return "", err
	}
	manifest := res.Stdout
	if !strings.Contains(manifest, "image: "+e.Image("operator")) {
		return "", fmt.Errorf("the operator's manifest does not name the image %s", e.Image("operator"))
	}
	if !strings.Contains(manifest, "--image-prefix="+e.imagePrefix()) {
		return "", fmt.Errorf("the operator's manifest does not pass --image-prefix=%s", e.imagePrefix())
	}
	return manifest, nil
}

// InstallConfigConnector installs the operator and Config Connector on one cluster and waits
// until Config Connector runs (in cluster mode or across all configured namespaces).
func (e *Env) InstallConfigConnector(ctx context.Context, t *testing.T, c *Cluster, operator string) error {
	if err := e.KubectlApply(ctx, c, operator, "--server-side"); err != nil {
		return err
	}
	if _, err := e.kubectl(ctx, c, "-n", operatorNamespace, "rollout", "status", "statefulset/configconnector-operator", "--timeout=10m"); err != nil {
		return err
	}
	if _, err := e.kubectl(ctx, c, "wait", "--for=condition=Established", "crd/configconnectors.core.cnrm.cloud.google.com", "--timeout=2m"); err != nil {
		return err
	}

	if len(e.cfg.namespaces) > 0 {
		// Namespaced mode
		ccConfig := fmt.Sprintf(`apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: %s
spec:
  mode: namespaced
  stateIntoSpec: Absent
`, configConnectorObj)
		if err := e.KubectlApply(ctx, c, ccConfig, "--server-side"); err != nil {
			return err
		}

		allNamespaces := e.cfg.namespaces
		for i, ns := range allNamespaces {
			targetProject := c.Project
			if e.cfg.secondaryProject != "" {
				if i%2 == 1 {
					targetProject = e.cfg.secondaryProject
				} else {
					targetProject = e.cfg.project
				}
			}
			nsYaml := fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: %s
  annotations:
    cnrm.cloud.google.com/project-id: %s
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: %s
spec:
  googleServiceAccount: %q
`, ns, targetProject, ns, c.GSA)
			if err := e.KubectlApply(ctx, c, nsYaml, "--server-side"); err != nil {
				return err
			}
		}

		err := Poll(ctx, t, "Config Connector managers on "+c.Name, 15*time.Minute, 10*time.Second, func() (bool, string, error) {
			managers, err := e.managers(ctx, c)
			if err != nil || len(managers) < len(allNamespaces) {
				count := 0
				if managers != nil {
					count = len(managers)
				}
				return false, fmt.Sprintf("%d of %d managers created", count, len(allNamespaces)), nil
			}
			ready := 0
			for _, m := range managers {
				if m.Status.ReadyReplicas >= 1 {
					ready++
				}
			}
			if ready < len(allNamespaces) {
				return false, fmt.Sprintf("%d of %d managers ready", ready, len(allNamespaces)), nil
			}
			return true, fmt.Sprintf("all %d managers ready", ready), nil
		})
		if err != nil {
			return err
		}
	} else {
		// Cluster mode
		configConnector := fmt.Sprintf(`apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: %s
spec:
  mode: cluster
  googleServiceAccount: %q
  stateIntoSpec: Absent
---
apiVersion: v1
kind: Namespace
metadata:
  name: %s
  annotations:
    cnrm.cloud.google.com/project-id: %s
`, configConnectorObj, c.GSA, testNamespace, c.Project)
		if err := e.KubectlApply(ctx, c, configConnector, "--server-side"); err != nil {
			return err
		}

		err := Poll(ctx, t, "Config Connector on "+c.Name, 15*time.Minute, 10*time.Second, func() (bool, string, error) {
			managers, err := e.managers(ctx, c)
			if err != nil || len(managers) == 0 {
				return false, "no manager yet", nil
			}
			for _, m := range managers {
				if m.Status.ReadyReplicas < 1 {
					return false, fmt.Sprintf("manager %s has no ready pod", m.Name), nil
				}
			}
			return true, "manager ready", nil
		})
		if err != nil {
			return err
		}
	}

	if _, err := e.kubectl(ctx, c, "-n", systemNamespace, "rollout", "status", "deployment/cnrm-webhook-manager", "--timeout=10m"); err != nil {
		return err
	}
	crds := []string{"wait", "--for=condition=Established", "--timeout=10m"}
	for _, r := range testResources {
		crds = append(crds, "crd/"+r.crd)
	}
	_, err := e.kubectl(ctx, c, crds...)
	return err
}

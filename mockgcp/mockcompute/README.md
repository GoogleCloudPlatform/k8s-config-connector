# MockCompute: behaviour beyond plain CRUD

Most Compute resources in mockcompute store what they are sent and return it. This page covers the places
where the mock does more than that. For the general approach, see the [mockgcp README](../README.md).
Behaviour here is modelled on GCE. Where it has not been checked against real GCP, this page says so.

## Public images

Public image projects are served from the `publicImages` table in [publicimages.go](publicimages.go).
`images.get` and `images.getFromFamily` build their responses from the table, and boot disks resolve their
`sourceImage` against it. A project is public if it appears in the table. Other projects use stored images.

| Project | Family | Image name | Notes |
|---|---|---|---|
| `debian-cloud` | `debian-11` | `debian-11-bullseye-v20231010` | |
| `debian-cloud` | `debian-12` | `debian-12-bookworm-v20261023` | |
| `cos-cloud` | `cos-81-lts` | `cos-81-12871-1196-0` | |
| `cos-cloud` | `cos-121-lts` | `cos-121-18867-90-42` | Placeholder. Name, id, status and size are invented. See the TODO in `publicimages.go`. |

## Lookup rules

For a public project, `images.get` and `images.getFromFamily` return `NotFound` for any name or family that is
not in the table. An empty family is never in the table, so it also returns `NotFound`. The messages are
`The resource 'projects/P/global/images/N' was not found` and
`The resource 'projects/P/global/images/family/F' was not found`.

Responses for public images omit `id`. See `sourceImageId` under boot disks.

### Source image references

`resolveSourceImage` resolves `initializeParams.sourceImage` on boot disks. A reference may be a path or a full
URL, where the `https://www.googleapis.com/compute/<version>/` or
`https://compute.googleapis.com/compute/<version>/` prefix is removed. These forms are accepted:

| Reference (after prefix removal) | Resolves to |
|---|---|
| `projects/P/global/images/family/F` | family F in project P |
| `global/images/family/F` | family F in the instance's project |
| `projects/P/global/images/N` | image N in project P |
| `global/images/N` | image N in the instance's project |
| `P/X` | image X in project P, then family X in project P (see below) |

`P/X` is ambiguous, and the mock resolves it as follows. It first looks for an image named X in project P. Only
if that returns `NotFound` does it look for family X in P. An image with the same name therefore takes
precedence over a family. If P is not a registered project, the name lookup returns `PermissionDenied` and the
family lookup is not tried.

Anything else is rejected with `InvalidArgument`, `source image "<ref>" is not valid`. This includes a bare
name with no project and paths with extra segments.

## How to add a public image

1. Get the image details with `gcloud compute images describe-from-family F --project P`.
1. Add an entry to `publicImages` in [publicimages.go](publicimages.go). Set `project`, `family`, `name`,
   `status`, `diskSizeGb` and `id` from that output. `description` is optional.
1. Keep the id `2443108620951880213` on the debian-cloud entries. It is shared on purpose: `disksv1.go` and
   existing goldens hard-code it.
1. Regenerate the affected goldens with `hack/compare-mock`, passing a fixture path without a trailing slash, for
   example `hack/compare-mock pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeinstance/computeinstancefromtemplate`.
1. Check `_http_mock.diff` by hand. `CompareGoldenFile` routes any file whose name contains `_http` through
   `compareHTTPLogs`, which parses the diff text as HTTP events. If that check passes, the golden is left
   unchanged, so a stale `.diff` can pass unnoticed. A regeneration run rewrites it only when the check fails,
   so it may or may not be updated ([#16225](https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/16225)).
   Compare each `_http_mock.diff` with `diff _http_old_controller_mock.log _http_mock.log` (GNU diff, not macOS
   `diff`), and regenerate it with that command when they differ.

## networkIP resolution

On instance insert (not on update), each `networkInterfaces[].networkIP` is handled as follows:

- An empty value, or a valid IPv4 or IPv6 literal, is stored unchanged.
- Any other value is treated as a reference, and must be one of:
  - `projects/P/regions/R/addresses/A`, where P is a project ID or number
  - `regions/R/addresses/A`, where the address is in the instance's project

  The stored value becomes the IP of that address.

On `instances.update`, references are stored as sent and are not resolved.

Errors, checked in this order:

| Condition | Code | Message |
|---|---|---|
| Value is not one of the two forms | `InvalidArgument` | `Invalid value for field 'resource.networkInterfaces[i].networkIP': '<value>'` |
| Project not found (ID or number) | `PermissionDenied` | `Project '<P>' not found or permission denied.` |
| Address not found | `NotFound` | `The resource 'projects/P/regions/R/addresses/A' was not found` |
| Address has no IP | `InvalidArgument` | Same as the first row |
| Address is in another project | `InvalidArgument` | `... '<value>'. IP address '<address>' (<ip>) is reserved by another project.` |
| Address is in another region | `InvalidArgument` | `... '<value>'. IP address '<address>' (<ip>) is in region R, but the instance is in region R2.` |

The order and wording of these checks are modelled on GCE. They are not verified against real GCP, which may
order them differently or word them differently.

Deferred:

- Allocating an IP when `networkIP` is omitted. The field is left empty.
- Mock addresses defaulting to `8.8.8.8`. `regionaladdress.go` and `globaladdress.go` set this when no address
  is given.

## Network interfaces and access configs

On instance insert, omitted network interface names and access config names and types are filled in. The GCE API
reference (instances REST reference) documents `nic0` as the default interface name (`nicN` format, server-generated),
and `External NAT` and `ONE_TO_ONE_NAT` as the default access config name and type. Whether GCE itself fills in an
omitted access config name is not verified (see the unverified list below). `accessConfigs[].natIP` is resolved as
`networkIP` is. `instances.addAccessConfig` and `instances.deleteAccessConfig` are implemented.

Defaults on insert:

- A network interface with an empty `name` is named `nic<i>`, where `i` is its index in `networkInterfaces`.
  Given names are kept.
- An access config with an empty `name` is named `External NAT`. An empty `type` is set to `ONE_TO_ONE_NAT`.

Address references in `natIP` are handled as described for `networkIP` above. An empty value or an IP literal is
stored unchanged. Any other value must be `projects/P/regions/R/addresses/A` or `regions/R/addresses/A`. A full
URL with the `https://www.googleapis.com/compute/<version>/` or `https://compute.googleapis.com/compute/<version>/`
prefix is also accepted. The stored value becomes the IP of that address. On
`instances.addAccessConfig`, the region is the instance's region, and `regions/R/addresses/A` is in the
instance's project.

On insert, addresses are resolved before anything is written: for each network interface in index order,
`accessConfigs[].natIP` is resolved for each access config in index order, then `networkIP`; the first failure is
returned and nothing is written.

Errors, checked in the same order as for `networkIP`. On insert, the field is
`resource.networkInterfaces[i].accessConfigs[j].natIP`. On `addAccessConfig`, it is `resource.natIP`.

| Condition | Code | Message |
|---|---|---|
| Value is not a recognised address path or URL | `InvalidArgument` | `Invalid value for field '<field>': '<value>'` |
| Project not found (ID or number) | `PermissionDenied` | `Project '<P>' not found or permission denied.` |
| Address not found | `NotFound` | `The resource 'projects/P/regions/R/addresses/A' was not found` |
| Address has no IP | `InvalidArgument` | Same as the first row |
| Address is in another project | `InvalidArgument` | `Invalid value for field '<field>': '<value>'. IP address '<address>' (<ip>) is reserved by another project.` |
| Address is in another region | `InvalidArgument` | `Invalid value for field '<field>': '<value>'. IP address '<address>' (<ip>) is in region R, but the instance is in region R2.` |

`instances.addAccessConfig` adds one access config to the interface whose `name` matches `networkInterface`,
and returns an operation of type `addAccessConfig`. The name and type defaults apply to the body. If the
interface already has an access config, the request is refused, as GCE allows one IPv4 access config per
interface.

`instances.deleteAccessConfig` removes the access configs on the interface whose `name` matches `accessConfig`.
Other interfaces are untouched. It returns an operation of type `deleteAccessConfig`.

| Condition | Code | Message |
|---|---|---|
| Instance not found | `NotFound` | `The resource 'projects/P/zones/Z/instances/I' was not found` |
| No interface with that name (including an empty name) | `InvalidArgument` | `Invalid value for field 'networkInterface': '<value>'` |
| `addAccessConfig`: the interface already has an access config | `InvalidArgument` | `At most one access config currently supported.` |
| `deleteAccessConfig`: no access config with that name (including an empty name) | `InvalidArgument` | `Invalid value for field 'accessConfig': '<value>'` |
| `addAccessConfig`: natIP errors | As above | As above, with field `resource.natIP` |

The order and wording of the natIP checks and of the `addAccessConfig` / `deleteAccessConfig` errors are
modelled on GCE. They are not verified against real GCP.

An external address in mock storage is set by `populateDefaults` in [regionaladdress.go](regionaladdress.go).
`addressType` is `EXTERNAL` when unset. `address` is `8.8.8.8` when unset, and `networkTier` is `PREMIUM`. `status`
is `RESERVED`. Resolution does not check `addressType`. It does not set `status` to `IN_USE` or add `users` to the
address.

**Unverified:** no real GCP access was available when this was written. The following are not checked against
GCE:

- Whether GCE accepts an address URL or path in `accessConfigs[].natIP`, on `instances.insert` and on
  `instances.addAccessConfig`.
- The default access config name when `name` is omitted.
- Every new error code and message in this section.

To check these against a real project:

1. Run `gcloud compute addresses create a293 --region us-central1` and note the IP.
1. Create a VM with `--no-address` in `us-central1-a`.
1. Run:

   ```sh
   curl -X POST -H "Authorization: Bearer $(gcloud auth print-access-token)" -H 'Content-Type: application/json' \
     'https://compute.googleapis.com/compute/v1/projects/P/zones/us-central1-a/instances/I/addAccessConfig?networkInterface=nic0' \
     -d '{"type":"ONE_TO_ONE_NAT","natIP":"https://www.googleapis.com/compute/v1/projects/P/regions/us-central1/addresses/a293"}'
   ```

   Expect a 200 operation, not a 400.
1. Run `gcloud compute instances describe I --zone us-central1-a --format='json(networkInterfaces[0].accessConfigs)'`.
   Expect `natIP` to be the reserved IP. The `name` shown also confirms or refutes the `External NAT` default.
1. Repeat with the `projects/P/regions/us-central1/addresses/a293` path, and with the URL in an
   `instances.insert` body. Use REST rather than `gcloud --address`, which may resolve names client-side.

Deferred:

- Allocating an ephemeral `natIP` when it is omitted. The field is left empty.
- Address type checks and `IN_USE` / `users` on addresses.
- `networkTier`, `kind` and interface `fingerprint` defaults.
- `updateAccessConfig`.
- Re-recording an end-to-end ComputeInstance fixture that uses a `natIP` address reference against real GCP with
  `hack/record-gcp`. This would confirm the same behaviour more strongly than the manual check above.
- `machineType` is stored as sent, not as GCE's full URL. This does not affect either controller's diff.
- Re-recording `_http.log` for `computeinstancebasicexample` and `computeinstancewithencrypteddisk` (and their `-direct` copies). Their `_http.log` files were produced by MockGCP before the real/mock log split, so they show address references echoed back and no interface `name`. They are skipped in `TestGoldenLogAlignment` until re-recorded.

## Boot disks

On instance insert, each attached disk that is `boot`, has `initializeParams`, has no `source`, and is not
`SCRATCH` gets a persistent disk created from its parameters. Every boot disk, networkIP and natIP is resolved
before anything is written.

- Disk name is `initializeParams.diskName`, or the instance name if that is empty. The disk is zonal, at
  `projects/P/zones/Z/disks/<name>`.
- If a disk with that name already exists in the zone, the insert fails with `AlreadyExists`.
- Size is `initializeParams.diskSizeGb`, then the source image's `diskSizeGb`, then 10 GB.
- Type is `initializeParams.diskType`, defaulting to `pd-standard`. Bare names resolve in the instance's zone.
- If `sourceImage` is set, the disk records `sourceImage` and `sourceImageId` from the resolved image. Reference
  errors are as described above.
- The disk's `users` contains the instance.
- The attached disk returned by the mock has `source` set to the disk's URL and no `initializeParams`. Missing
  `type`, `mode`, `interface`, `deviceName` and `diskSizeGb` are filled in.
- If a later disk or the instance itself cannot be created, the disks already created by that insert are deleted
  on a best-effort basis.

On `instances.delete`, the instance is removed first. Then, for each attached disk whose `source` is a zonal disk:

- If `autoDelete` is set, the disk is deleted.
- Otherwise, the instance is removed from the disk's `users`.

Failures in this step are logged, not returned. The mock does not default `autoDelete` for boot disks, so a disk
created from `initializeParams` without `autoDelete` is kept.

Deferred:

- `users` on disks attached by `source`. Inserting with an existing disk, or calling `attachDisk`, does not add the
  instance to `users`.
- Resolving project numbers in `sourceImage`. `projects/<number>/global/images/<name>` and `<number>/<name>`
  return `PermissionDenied`, because the name lookup uses `GetProjectByID`. The family forms do not look up a
  project and return `NotFound`.

## Issue #293 coverage

[#293](https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/293) covers ComputeInstance
immutable-field errors on `networkInterface.0.networkIP` and `bootDisk.0.initializeParams.0.image`. This does not
fix the issue. Its relevant coverage is:

- **AC1** (address reference as networkIP): the mock stores the resolved IP. The issue thread indicates GCE does
  too: the reporter's VM got the reserved IP, a maintainer reproduced the `networkInterface.0.NetworkIp` error with
  an address selfLink and avoided it with the literal IP, and a GCE insert error quotes the address together with
  its IP. This was not checked against a real `instances.get` response. A test can check that an address reference
  in `networkIpRef` causes no immutable-field error and no perpetual diff.
- **AC2** (image family as `sourceImageRef`): image families (debian, COS) resolve in `sourceImage`, and the boot
  disk records the concrete image via `sourceImageId`. This lets a test check that a family reference causes no
  immutable boot-image error.
- **AC3** (restart loop): the mock implements `addAccessConfig` / `deleteAccessConfig` and natIP resolution, so a
  test can replay the five operations listed in the issue: delete access config, add access config, stop, set
  machine type, start. Two loop sources reproduced in unit tests and the mock are fixed in the provider by
  [#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232), and the
  `computeinstance-293-natip-machinetype` fixture replays the cycle end to end in the mock. The reporter's own
  trigger is unconfirmed.
- **AC4** (GKE add-on version lag) and **AC5** (GKE to KCC version mapping docs) are out of scope.

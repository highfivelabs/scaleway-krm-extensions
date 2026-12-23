# scaleway-krm-extensions

Kubernetes kinds for the Scaleway resources that Terraform's
`scaleway/scaleway` provider manages: instances, block volumes, VPCs,
Kubernetes clusters, managed databases, Redis, serverless containers,
functions and jobs, IAM, DNS, secrets and more.

By the numbers: the API has 75 resources that can be declared, and **73 have
a kind** (97%). [docs/coverage](docs/coverage/README.md) lists them all, and
[priority.csv](docs/coverage/priority.csv) says why the other 2 have none. The
73 kinds stand in for **66 of 165** `scaleway/scaleway` resources. The other
99 are drafts (see "Not covered").

**Readiness:** every kind is `fake`: proven against the fake API built from
`types.yaml` (`TestEveryKindOnFake`), not against the real API. Most are a
first pass from the specs, with few hand-made corrections, and what the real
API reads back (compare rules, actions, settling) is unchecked.
There is no live test account yet, so `hack/live/live.yaml` lists no kinds.

## How it works

Scaleway serves one OpenAPI spec per product. `hack/gen/vendor.yaml` pins
each file's sha256, and `hack/gen/fetch-specs.sh` downloads them and refuses
any other. [krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator reads them with `vendor.yaml` (two kinds are written by hand, in
`hack/gen/kinds`) and writes:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list, with the draft kinds' open items

One generic manager (`cmd/manager`) runs every kind on krm-rest-runtime's
reconciler: it creates the resource, reads it back every 10 minutes and puts
back anything changed outside Kubernetes, and deletes it with the object.
Spec fields keep the API's own names, so Scaleway's API reference applies
field for field. Path parameters, including `zone` and `region`, are spec
fields too. Requests are limited to 1 a second, unless the manager's
`--api-qps` names another.

## Install

```sh
kubectl kustomize config/default | KO_DOCKER_REPO=<registry> ko resolve -f - | kubectl apply --server-side -f -
```

Then, in each namespace that manages Scaleway resources, a Secret with
`secretKey` (an IAM API key's secret key) and a Connection named `default`
(`config/samples/connection.yaml`). Secret values go in a Kubernetes Secret,
not the spec: `spec.secretRefs: {<field>: {name, key}}` fills that body
field.

To run only some API groups, install those groups' CRDs from `config/crds`
and pass `--groups` to the manager.

## Kinds

All are `v1alpha1`. `zz_generated.report.md` gives each kind's API path,
shape and Terraform equivalent.

| API group | Kinds |
| --- | --- |
| `apple.scaleway.hfl.dev` | `AppleSiliconRunner`, `AppleSiliconServer` |
| `baremetal.scaleway.hfl.dev` | `BaremetalServer` |
| `block.scaleway.hfl.dev` | `BlockSnapshot`, `BlockVolume` |
| `container.scaleway.hfl.dev` | `Container`, `ContainerCron`, `ContainerDomain`, `ContainerNamespace`, `ContainerToken`, `ContainerTrigger` |
| `domain.scaleway.hfl.dev` | `DomainSslCertificate`, `DomainZone` |
| `edge.scaleway.hfl.dev` | `EdgeServicesPipeline` |
| `file.scaleway.hfl.dev` | `FileFilesystem`, `FileSnapshot` |
| `function.scaleway.hfl.dev` | `Function`, `FunctionCron`, `FunctionDomain`, `FunctionNamespace`, `FunctionToken`, `FunctionTrigger` |
| `iam.scaleway.hfl.dev` | `IamApiKey`, `IamApplication`, `IamGroup`, `IamPolicy`, `IamSecuritySettings`, `IamSshKey`, `IamUser` |
| `inference.scaleway.hfl.dev` | `InferenceDeployment`, `InferenceModel` |
| `instance.scaleway.hfl.dev` | `InstanceImage`, `InstanceIp`, `InstancePlacementGroup`, `InstancePrivateNic`, `InstanceSecurityGroup`, `InstanceSecurityGroupRules`, `InstanceServer`, `InstanceSnapshot`, `InstanceVolume` |
| `interlink.scaleway.hfl.dev` | `InterlinkLink`, `InterlinkRoutingPolicy` |
| `ipam.scaleway.hfl.dev` | `IpamIp` |
| `job.scaleway.hfl.dev` | `JobDefinition`, `JobSecret`, `JobTrigger` |
| `k8s.scaleway.hfl.dev` | `K8sCluster` |
| `key.scaleway.hfl.dev` | `KeyManagerKey` |
| `mailbox.scaleway.hfl.dev` | `Mailbox`, `MailboxDomain`, `MailboxForwarding`, `MailboxForwardingSettings` |
| `rdb.scaleway.hfl.dev` | `RdbDatabaseBackup`, `RdbInstance`, `RdbPrivilege`, `RdbReadReplica` |
| `redis.scaleway.hfl.dev` | `RedisCluster` |
| `registry.scaleway.hfl.dev` | `RegistryNamespace` |
| `secret.scaleway.hfl.dev` | `Secret`, `SecretVersion` |
| `tem.scaleway.hfl.dev` | `TemOfferSubscription`, `TemProjectSettings`, `TemWebhook` |
| `vpc.scaleway.hfl.dev` | `Vpc`, `VpcAcl`, `VpcConnector`, `VpcGatewayNetwork`, `VpcIngressRule`, `VpcPrivateNetwork`, `VpcPublicGateway`, `VpcPublicGatewayIp`, `VpcPublicGatewayPatRule`, `VpcRoute` |

What to know of some of them:

- **Secrets the API answers** never go in the status. Set
  `spec.writeSecretRef: {name}` to get them in a Secret that the object owns.
  The API shows an `IamApiKey`'s `secret_key` once, when the key is made, so
  set it from the start. The others are a `DomainSslCertificate`'s
  `private_key`, an `RdbDatabaseBackup`'s `download_url`, a `BaremetalServer`'s
  rescue password, a `ContainerToken`'s and a `FunctionToken`'s `token`, and
  the passwords and tokens of `AppleSiliconServer` (its `vnc_url` has the
  password in it) and `AppleSiliconRunner`.
- **`IamPolicy`** holds the policy's whole list of rules, and puts back a rule
  changed elsewhere. With `krm.hfl.dev/reconcile-policy: observe`, a
  difference in the rules is not reported.
- **`K8sCluster`**: a change of `version` upgrades the control plane. Its
  pools keep theirs. With `auto_upgrade` on, set `version` to what Scaleway
  upgraded it to: the API refuses an earlier one. Deleting the cluster
  deletes its pools, and keeps its volumes, private networks and load
  balancers.
- **`VpcPublicGateway`**: deleting it keeps its IP address, which is still
  paid for.
- **`TemOfferSubscription`** changes the plan a project pays for. It,
  `TemProjectSettings`, `IamSecuritySettings` and `MailboxForwardingSettings`
  are settings: deleting the object leaves them as they are.

## Not covered

The 99 other Terraform resource types have a draft kind each, listed with
its open items in `zz_generated.report.md`. A draft is never reconciled, and
its CRD is in `config/crds/drafts`, outside the install bundle. Object
Storage uses the S3 protocol rather than this REST API, so the object types
are not candidates for kinds here.

## For agents (MCP)

`cmd/mcp` serves this repository's kinds over the Model Context Protocol
(stdio). `.mcp.json` registers it, so an agent session opened in this
repository has it without setup. Elsewhere, run it from the repository root:

```sh
go run ./cmd/mcp
```

Nothing it does reaches the real API. krm-rest-runtime's README ("For
agents") lists its tools.

## Regenerate

```sh
hack/gen/generate.sh             # needs python3 + pyyaml, and krm-rest-runtime beside this repo
go test ./...
```

`hack/gen/api-kinds.patch` changes a copy of the pinned generator, for kinds
that Terraform has no type for and for bodies whose variants only say which
field is required.

When Scaleway changes a spec, `generate.sh` stops and prints the new sha256:
review the change, set it in `hack/gen/vendor.yaml`, delete
`hack/gen/specs/` and run `generate.sh` again. Scaleway's site sometimes
refuses an automated download (HTTP 403); run the script again.

# scaleway-krm-extensions

Kubernetes kinds for the Scaleway resources that Terraform's
`scaleway/scaleway` provider manages: instances, block volumes, VPCs,
Kubernetes clusters, managed databases, Redis, serverless containers,
functions and jobs, IAM, DNS, secrets and more.

By the numbers: this repository has **59 kinds**, standing in for **59 of
165** `scaleway/scaleway` resources. The other 106 are drafts (see "Not
covered").

**Readiness:** every kind is `fake`: proven against the fake API built from
`types.yaml` (`TestEveryKindOnFake`), not against the real API. This is a
first pass from the specs: no kind has a hand-made correction yet, and what
the real API reads back (compare rules, actions, settling) is unchecked.
There is no live test account yet, so `hack/live/live.yaml` lists no kinds.

## How it works

Scaleway serves one OpenAPI spec per product. `hack/gen/vendor.yaml` pins
each file's sha256, and `hack/gen/fetch-specs.sh` downloads them and refuses
any other. [krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator reads them with `vendor.yaml` and writes:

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
| `domain.scaleway.hfl.dev` | `DomainZone` |
| `edge.scaleway.hfl.dev` | `EdgeServicesPipeline` |
| `file.scaleway.hfl.dev` | `FileFilesystem` |
| `function.scaleway.hfl.dev` | `Function`, `FunctionCron`, `FunctionDomain`, `FunctionNamespace`, `FunctionToken`, `FunctionTrigger` |
| `iam.scaleway.hfl.dev` | `IamApiKey`, `IamApplication`, `IamGroup`, `IamPolicy`, `IamSshKey`, `IamUser` |
| `inference.scaleway.hfl.dev` | `InferenceDeployment`, `InferenceModel` |
| `instance.scaleway.hfl.dev` | `InstanceImage`, `InstancePlacementGroup`, `InstancePrivateNic`, `InstanceSecurityGroup`, `InstanceSecurityGroupRules`, `InstanceServer`, `InstanceSnapshot`, `InstanceVolume` |
| `interlink.scaleway.hfl.dev` | `InterlinkLink`, `InterlinkRoutingPolicy` |
| `job.scaleway.hfl.dev` | `JobDefinition`, `JobTrigger` |
| `k8s.scaleway.hfl.dev` | `K8sCluster` |
| `key.scaleway.hfl.dev` | `KeyManagerKey` |
| `mailbox.scaleway.hfl.dev` | `Mailbox`, `MailboxDomain`, `MailboxForwarding` |
| `rdb.scaleway.hfl.dev` | `RdbInstance`, `RdbPrivilege`, `RdbReadReplica` |
| `redis.scaleway.hfl.dev` | `RedisCluster` |
| `registry.scaleway.hfl.dev` | `RegistryNamespace` |
| `secret.scaleway.hfl.dev` | `Secret`, `SecretVersion` |
| `vpc.scaleway.hfl.dev` | `Vpc`, `VpcAcl`, `VpcConnector`, `VpcGatewayNetwork`, `VpcIngressRule`, `VpcPrivateNetwork`, `VpcRoute` |

## Not covered

The 106 other Terraform resource types have a draft kind each, listed with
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

When Scaleway changes a spec, `generate.sh` stops and prints the new sha256:
review the change, set it in `hack/gen/vendor.yaml`, delete
`hack/gen/specs/` and run `generate.sh` again. Scaleway's site sometimes
refuses an automated download (HTTP 403); run the script again.

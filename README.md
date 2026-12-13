# release-beacon

**Safe multi-region releases with Kargo and Argo CD on the Akuity Platform, governing and deploying to local `kind` clusters.**

`beacon` is a tiny web service whose page shows *which version runs where*: version, colour, stage,
region and the Kargo Freight that put it there.

## Why this Use Case

After following the Kargo Tutorial, the idea was to implement a custom application
to have control over code updates and Platform updates, simulating Application Team
and Platform Team work.

The main focus of the project is to highlight the advantages of the GitOps approach
with the boost of the Akuity Platform.

Since the runtime is only composed of three local clusters, this example does not show the
real value of adopting the Akuity Platform, but gives a solid foundation for it.

Core features of the project are based on the OSS Kargo and Argo CD features, with some
additions from the Akuity Platform, in particular:

- AI assistance in debugging failed verifications and promotions
- custom Promotion steps available only with Akuity Enterprise Kargo and Argo CD
distributions.

## What this repo does

| Scenario | Akuity / Kargo capability |
| --- | --- |
| New application tags walks promotion pipeline alone | Warehouse discovery, Freight, auto-promotion per Stage |
| Change only the colour in Helm values | Git + image **in the same Freight** |
| Turn on a buggy feature flag | **Verification** (AnalysisTemplate) stops the Freight in `test` |
| Promote to prod-eu and prod-us | Two prod "regions" with **two governance models**: prod-eu = pull request on the rendered manifests, prod-us = approval in the Kargo UI |
| Close the prod-eu PR / reject in the Kargo UI | A release can be rejected in Git (code review) or in the platform (approval with audit trail) |
| Bug found in prod-eu | **Rollback** with previous Freight |
| Delete the Deployment by hand | Argo CD self-heal on a cluster that SaaS cannot reach inbound |
| One promotion recipe for 5 Stages | `PromotionTask`, Helm rendered to `stage/<name>` branches |

## Repo layout

```
app/                  Example app source code
.github/workflows/    Build pipeline
charts/beacon/        Helm chart (default values - simulates a Platform-team pre-approved Helm chart)
env/<stage>/          Per-stage Helm values (simulates the Application team customizations)
clusters/             kind configs for the 3 local clusters
akuity/argocd/        Argo CD instance, clusters, ApplicationSet
akuity/kargo/         Kargo instance and self-hosted agent
kargo/                Kargo manifests to be applied
```

Kargo is configured to watch only the `env` and `charts` folders through the Warehouse, to simulate the fact that the manifests
and configurations of the Kargo and Argo CD instances live in another repository.

---

## Setup

### 0. Prerequisites

`docker`, `kind`, `kubectl`, `akuity`, `kargo`, `argocd`, `gh`. An Akuity Platform organization.

```bash
cp env.sh.example env.sh   # fill in KARGO_GIT_PAT and GITHUB_USER
source env.sh              # KUBECONFIG now points to ./.kube/config (local kind clusters only)
```

The setup has been designed to avoid applying resources using undesired kubecontexts.

### 1. GitHub repo and first image

Create the repository and a tag following semantic versioning (vX.X.X).
Wait for the `build-image` workflow, then make the package public.

### 2. Local clusters

```bash
kind create cluster --config clusters/nonprod.yaml --kubeconfig "$KUBECONFIG"
kind create cluster --config clusters/prod-eu.yaml --kubeconfig "$KUBECONFIG"
kind create cluster --config clusters/prod-us.yaml --kubeconfig "$KUBECONFIG"
```

Check that you can see only the kind clusters when browsing contexts.

### 3. Argo CD on Akuity

```bash
akuity login
akuity config set --organization-id <your-org-id>
akuity argocd apply -f akuity/argocd/
```

When the instance is healthy in the UI, install one agent per cluster:

```bash
akuity argocd cluster get-agent-manifests --instance-name release-beacon nonprod \
  | kubectl --context kind-beacon-nonprod apply -f -

akuity argocd cluster get-agent-manifests --instance-name release-beacon prod-eu \
  | kubectl --context kind-beacon-prod-eu apply -f -

akuity argocd cluster get-agent-manifests --instance-name release-beacon prod-us \
  | kubectl --context kind-beacon-prod-us apply -f -
```

The `beacon-*` Applications show an error until the first promotion creates their `stage/*` branch. That is expected.

### 4. Kargo on Akuity

1. Set `spec.version` in `akuity/kargo/kargo.yaml` to the latest version offered in the UI.
2. Put the Argo CD instance ID in `remoteArgocd` in `akuity/kargo/agent.yaml`.

```bash
akuity kargo apply -f akuity/kargo/
akuity kargo agent get-manifests --instance-name release-beacon local \
  | kubectl --context kind-beacon-nonprod apply -f -
akuity kargo apply --name release-beacon -f kargo/
```

Set up the GitHub PAT in Kargo in the settings of the Project.

### 5. Production gates

Two regions, two ways to govern a release:

| Stage | PromotionTask | Gate |
| --- | --- | --- |
| prod-eu | `kargo/promotion-task-pr.yaml` | Kargo pushes to a temporary branch `kargo/promotion/<name>`, opens a PR into `stage/prod-eu` and waits for the merge |
| prod-us | `kargo/promotion-task-approval.yaml` | Kargo waits for **Approve** in the Kargo UI (`wait-for-approval`), then renders and pushes directly |

The `wait-for-approval` step has been set up at the beginning of the promotion pipeline. It might be better to put it after the rendering of the manifests,
but that is a choice of the Platform team.

For prod-eu, on GitHub:

1. **The target branch must exist** before the first PR. Skip this if you already promoted to prod-eu once:

2. **Protect it:** using Repository Ruleset.

3. **Tidy up:** Settings → General → "Automatically delete head branches", so merged `kargo/promotion/*` branches go away.

Application entrypoints:

- dev <http://localhost:8081>
- test <http://localhost:8082>
- staging <http://localhost:8083>
- prod-eu <http://localhost:8091>
- prod-us <http://localhost:8092>

---

## The Use Case, step by step

1. **New version flows by itself.** Change something visible in `app/main.go`, then
   create a new tag. It reaches dev, passes the smoke test in test and lands in staging.
2. **Config is promoted like code.** Change `color` in `charts/beacon/values.yaml`, push to `main`.
   The new Freight carries the *same* image with the *new* commit.
3. **Bad release is stopped.** Set `features.newGreeting: true`, push. dev gets it, pods are healthy,
   but the `test` verification fails (`/api/hello` → 500). staging never sees this Freight.
   Ask the Akuity AI assistant why the Freight stopped: it should point to the failed smoke test.
   Revert the flag: the next Freight flows again.
4. **Two ways to say yes.** In the Kargo UI promote the staging Freight to `prod-eu` and `prod-us`.
   - prod-eu: a PR appears on GitHub. The diff is the exact YAML that will run in production
     (image tag, replicas, env vars). Merge it: Argo CD deploys it.
   - prod-us: the Promotion waits on `wait-for-approval`. Click **Approve** in the Kargo UI: it renders,
     pushes and deploys. The step output records who approved and when.
5. **Two ways to say no.** With the next Freight, close the prod-eu PR without merging, and click
   **Reject** on prod-us. Both Promotions fail; both regions stay on their version.
6. **Rollback.** Promote the previous Freight to `prod-eu` and merge its PR. The page turns back to the old version and colour.
7. **Self-heal.** Delete every application workload from the local clusters in the `beacon-*` namespaces: Argo CD brings them back.

## Project assumptions and tradeoffs

Assumptions:

- runtime clusters are only local kind instances, they do not simulate real-world resources or
networking;
- only one Kargo agent to execute every promotion
- A really simple smoke test as quality gate for promotion checks
- GitHub repository and application packages are public, so no authentication or
authorization is set up (apart from the basic PAT)
- no SSO has been set up with Dex

Implementation tradeoffs:

- the setup is based on Akuity-managed Kargo and Argo CD instances, with only local agents
that reach out to these instances and no inbound traffic is needed, but this exposes the
Application and Platform teams to depend on connectivity and Akuity availability to deploy
- Project setup is simple, with only one Kargo agent to manage every promotion pipeline.
But if the agent is offline, or a nonprod cluster outage is in progress, even
production pipelines are unavailable
- the rendered YAMLs are visible in Git, so everything is versioned and available, but
this can lead to many branches and requires an external actor with write permission on the repository,
so it is very dependent on Platform team policies
- hotfixes in production need to pass every step of the promotion pipeline, so an urgent
fix could take more time to be applied - this can be overcome with manual approval steps
in Kargo, but still there is more work to do
- a simple smoke test has been implemented to avoid buggy release promotions, but it's a
weak approach in more structured contexts

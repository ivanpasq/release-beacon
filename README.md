# release-beacon

**Safe multi-region releases with Kargo and Argo CD on the Akuity Platform — running entirely on a localhost.**

`beacon` is a tiny web service whose page shows *which version runs where*: version, colour, stage,
region and the Kargo Freight that put it there. It makes every promotion visible at a glance.

## What this repo do

| Scenario | Akuity / Kargo capability |
|---|---|
| Tag `v1.1.0` → it walks to staging alone | Warehouse discovery, Freight, auto-promotion per Stage (ProjectConfig) |
| Change only the colour in Helm values | Git + image **in the same Freight**: config is promoted like code |
| Turn on a buggy feature flag | **Verification** (AnalysisTemplate) stops the Freight in `test`; it never reaches staging |
| Promote to prod-eu and prod-us | **Parallel** fan-out to two "regions", each gated by a **pull request on the rendered manifests** |
| Close the prod PR instead of merging | The Promotion fails: rejecting a release is a code-review decision, tracked on GitHub |
| Bug found in prod-eu | **Rollback** = promote the previous Freight, one click |
| Delete the Deployment by hand | Argo CD self-heal on a cluster that SaaS cannot reach inbound |
| Change a Stage by pushing to `main` | The Kargo pipeline itself is GitOps: Argo CD syncs `kargo/` into Kargo |
| One promotion recipe for 5 Stages | `PromotionTask`, Helm rendered to `stage/<name>` branches (rendered-manifests pattern) |

## Repo layout

```
app/                  Go service + Dockerfile
.github/workflows/    Tag v*.*.* → multi-arch image on GHCR
charts/beacon/        Helm chart (defaults)
env/<stage>/          Per-stage Helm values (stage, region, NodePort, replicas)
clusters/             kind configs for the 3 local clusters
akuity/argocd/        Declarative Argo CD instance, clusters, ApplicationSet, kargo-pipeline app  (akuity argocd apply)
akuity/kargo/         Declarative Kargo instance and self-hosted agent       (akuity kargo apply)
kargo/                Project, ProjectConfig, Warehouse, PromotionTasks (direct push / PR), AnalysisTemplate, Stages
```

Branches: `main` is written by humans. `stage/<name>` holds rendered manifests and is written **only by Kargo**:
directly for dev/test/staging, through a **merged pull request** for `stage/prod-*`.

---

## Setup

### 0. Prerequisites

Docker, `kind`, `kubectl`, `akuity`, `kargo`, `argocd`, `gh`. An Akuity Platform organization.

```bash
cp env.sh.example env.sh   # fill in KARGO_GIT_PAT
source env.sh              # KUBECONFIG now points to ./.kube/config (local kind clusters only)
```

### 1. GitHub repo and first image

```bash
gh repo create "$GITHUB_USER/release-beacon" --public --source . --push
git tag v1.0.0 && git push origin v1.0.0
```

Wait for the `build-image` workflow, then make the package public:
GitHub → your profile → Packages → `release-beacon` → Package settings → Change visibility → Public.

### 2. Local clusters

```bash
kind create cluster --config clusters/nonprod.yaml --kubeconfig "$KUBECONFIG"
kind create cluster --config clusters/prod-eu.yaml --kubeconfig "$KUBECONFIG"
kind create cluster --config clusters/prod-us.yaml --kubeconfig "$KUBECONFIG"
kubectl config get-contexts   # only kind-beacon-* must appear
```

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
```

The pipeline itself (`kargo/`) is managed with GitOps: Argo CD syncs it into Kargo.

1. Argo CD UI → Clusters → **+ Integration** → select the Kargo instance `release-beacon`, name it `kargo`.
2. Argo CD now picks up `akuity/argocd/kargo-pipeline.yaml` (applied in step 3; re-run
   `akuity argocd apply -f akuity/argocd/` if you added it later).
3. From now on, change the pipeline by pushing to `main`: no manual `apply`.

Give Kargo write access to the repo: Kargo UI → project `release-beacon` → Settings → Credentials →
add a **Git** credential for `https://github.com/<you>/release-beacon` with username and `KARGO_GIT_PAT`.

The Warehouse discovers `1.0.0` within 2 minutes and the Freight flows to staging by itself.

### 5. Production gate on GitHub

The prod Stages use `kargo/promotion-task-pr.yaml`: Kargo pushes the rendered manifests to a temporary
branch `kargo/promotion/<name>`, opens a PR into `stage/prod-eu` (or `prod-us`) and waits for the merge.

1. **Target branches must exist** before the first PR. Skip this if you already promoted to prod once:

   ```bash
   git switch --orphan stage/prod-eu
   git commit --allow-empty -m "init stage/prod-eu"
   git push origin stage/prod-eu

   git switch --orphan stage/prod-us
   git commit --allow-empty -m "init stage/prod-us"
   git push origin stage/prod-us

   git switch main
   ```

2. **Protect them:** repo Settings → Rules → Rulesets → New branch ruleset, target `stage/prod-*`:
   "Require a pull request before merging" (0 approvals: on a personal repo you are also the PR author),
   "Block force pushes", "Restrict deletions".
3. **Tidy up:** Settings → General → "Automatically delete head branches", so merged `kargo/promotion/*` branches go away.

Open: dev <http://localhost:8081> · test <http://localhost:8082> · staging <http://localhost:8083> ·
prod-eu <http://localhost:8091> · prod-us <http://localhost:8092>

---

## The demo, scene by scene

1. **New version flows by itself.** Change something visible in `app/main.go`, then
   `git tag v1.1.0 && git push --tags`. Watch it reach dev, pass the smoke test in test, land in staging.
2. **Config is promoted like code.** Change `color` in `charts/beacon/values.yaml`, push to `main`.
   The new Freight carries the *same* image with the *new* commit.
3. **Bad release is stopped.** Set `features.newGreeting: true`, push. dev gets it, pods are healthy,
   but the `test` verification fails (`/api/hello` → 500). staging never sees this Freight.
   Revert the flag: the next Freight flows again.
4. **Prod is a code review.** In the Kargo UI promote the staging Freight to `prod-eu` and `prod-us`.
   Two PRs appear on GitHub. The diff is the exact YAML that will run in production (image tag, replicas,
   env vars). Merge the `prod-eu` one: Argo CD deploys it. The `prod-us` Promotion keeps waiting.
5. **Reject a release.** Close the `prod-us` PR without merging: that Promotion fails, prod-us stays on its version.
6. **Rollback.** Promote the previous Freight to `prod-eu` and merge its PR. The page turns back to the old version and colour.
7. **Self-heal.** `kubectl --context kind-beacon-prod-us -n beacon-prod-us delete deploy beacon` — Argo CD brings it back.

## Teardown

```bash
kind delete cluster --name beacon-nonprod --kubeconfig "$KUBECONFIG"
kind delete cluster --name beacon-prod-eu --kubeconfig "$KUBECONFIG"
kind delete cluster --name beacon-prod-us --kubeconfig "$KUBECONFIG"
```

Delete the Kargo and Argo CD instances from the Akuity UI.


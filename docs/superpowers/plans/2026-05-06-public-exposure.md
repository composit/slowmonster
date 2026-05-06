# Public Exposure of Slowmonster Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose slowmonster (HTTP web at :8080/:8081, gRPC at :50051/:50052) publicly via `slowmonster.com` and `slowmo.sh` (with `staging.` subdomains), terminating TLS at a single AWS ALB in front of the existing host (formerly "bastion").

**Architecture:** One internet-facing ALB on :443 with a multi-SAN ACM cert, host-header routing to four target groups on the existing host instance. DNS via Route53 (registrar stays Namecheap). Three small slowmonster app additions (HTTP `/healthz`, gRPC `Health`, `noAuth` allowlist entry). Cosmetic `bastion` → `host` rename in the infra repo (Phase A only — no AWS-side resource churn).

**Tech Stack:** Go 1.26 (slowmonster: `cmd/server`, `web/`, `internal/auth/`), Terraform with AWS provider ~> 5.0, Route53, ACM, ALB, ECS-style instance-target target groups.

**Reference:** Design spec at `docs/superpowers/specs/2026-05-06-public-exposure-design.md`.

---

## Repos and worktrees used in this plan

This plan touches two repositories:

- **slowmonster repo** (`git@git.sr.ht:~mr_mattr/slowmonster`). Worktree already exists at `/home/matt/repos/slowmonster/trees/public-exposure` on branch `public-exposure`. All Phase 1 tasks are in this worktree.
- **infra repo** (`git@git.sr.ht:~mr_mattr/infra`). Worktree to be created in Task 5 at `/home/matt/repos/infra/trees/expose-slowmonster` on a new branch `expose-slowmonster`. All Phase 2–6 tasks are in this worktree.

Each task's **Files** block names which repo it operates in.

---

## Phase 1: App-side changes (slowmonster repo)

### Task 1: Add HTTP `/healthz` endpoint

**Repo:** slowmonster (worktree `trees/public-exposure`)

**Files:**
- Modify: `web/server.go` (register the new route on the mux, before the auth-required routes)
- Create test: append `TestHealthz` to `web/handlers_test.go`
- Create handler: append `healthz` method to an existing handlers file. The simplest spot is `web/handlers.go` — open it and add the method at the end.

- [ ] **Step 1: Write the failing test**

Append to `web/handlers_test.go`:

```go
func TestHealthz(t *testing.T) {
	t.Parallel()

	h := &handlers{}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()

	h.healthz(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if got := strings.TrimSpace(w.Body.String()); got != "ok" {
		t.Errorf("body = %q, want %q", got, "ok")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /home/matt/repos/slowmonster/trees/public-exposure
just test -run TestHealthz ./web/...
```

Expected: FAIL with `h.healthz undefined (type *handlers has no field or method healthz)`.

- [ ] **Step 3: Add the handler method**

Append to `web/handlers.go`:

```go
// healthz is a simple liveness check for load balancers. No auth, no DB.
func (h *handlers) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}
```

- [ ] **Step 4: Register the route on the mux**

In `web/server.go`, locate the `// Auth routes (no auth middleware)` comment block (around line 56). Add the healthz registration immediately after `mux.HandleFunc("POST /logout", h.logout)`:

```go
	// Health check (no auth — for load balancer probes)
	mux.HandleFunc("GET /healthz", h.healthz)
```

- [ ] **Step 5: Run test to verify it passes**

```bash
just test -run TestHealthz ./web/...
```

Expected: PASS.

- [ ] **Step 6: Run the full test suite**

```bash
just test ./web/...
```

Expected: all PASS, no regressions.

- [ ] **Step 7: Lint**

```bash
just lint
```

Expected: no errors. If `nilaway` complains about `_, _ = w.Write(...)`, it's actually fine — that's the conventional way to discard the count and error from `Write`. Investigate any failures before proceeding.

- [ ] **Step 8: Commit**

```bash
git add web/server.go web/handlers.go web/handlers_test.go
git commit -m "feat(web): add /healthz endpoint for load balancer probes"
```

---

### Task 2: Add gRPC `Health` service and update `noAuth` allowlist

**Repo:** slowmonster

**Files:**
- Modify: `internal/auth/interceptor.go:39` (the `noAuth` slice)
- Modify: `internal/auth/interceptor_test.go` (add a case to `TestIsAuthRoute`)
- Modify: `cmd/server/main.go` (register the gRPC health service in `serve()`)

The `noAuth` allowlist test gives us TDD coverage for the auth-bypass behavior. The gRPC service registration in `cmd/server/main.go` doesn't have a tight unit-test target — we cover that via manual gRPC-call verification after deploy.

- [ ] **Step 1: Write the failing test case**

In `internal/auth/interceptor_test.go`, add a new case to the `TestIsAuthRoute` table. The test currently has cases for `/api.SessionServ/Create` and `/api.UserServ/CreateUser` returning `false`. Add this case alongside them (after the `"create user route"` case):

```go
		{
			name:     "grpc health check route",
			route:    "/grpc.health.v1.Health/Check",
			expected: false,
		},
```

- [ ] **Step 2: Run test to verify it fails**

```bash
just test -run TestIsAuthRoute ./internal/auth/...
```

Expected: FAIL — the new case fails because `/grpc.health.v1.Health/Check` is not yet in `noAuth`, so `isAuthRoute` returns `true`.

- [ ] **Step 3: Update the `noAuth` allowlist**

In `internal/auth/interceptor.go`, change line 39 from:

```go
var noAuth = []string{"/api.SessionServ/Create", "/api.UserServ/CreateUser"}
```

to:

```go
var noAuth = []string{
	"/api.SessionServ/Create",
	"/api.UserServ/CreateUser",
	"/grpc.health.v1.Health/Check",
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
just test -run TestIsAuthRoute ./internal/auth/...
```

Expected: PASS.

- [ ] **Step 5: Register the gRPC health service in `cmd/server/main.go`**

In `cmd/server/main.go`, two edits:

1. Add to the import block (alongside the other `google.golang.org/grpc` imports):

```go
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
```

2. In `serve()`, immediately after the existing service registrations (after `api.RegisterUserServServer(grpcServer, &s)` — currently around line 67), add:

```go
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
```

The empty service name (`""`) is the standard "overall server" status that ALB's gRPC health check sends when no service is specified.

- [ ] **Step 6: Run `go mod tidy` to make sure the imports resolve**

```bash
go mod tidy
```

Expected: `google.golang.org/grpc/health` and `google.golang.org/grpc/health/grpc_health_v1` are already transitively present (grpc bundles them). No new module additions to `go.mod`.

- [ ] **Step 7: Build the server binary**

```bash
just build
```

Expected: `build/server` and `build/migrate` produced without errors.

- [ ] **Step 8: Smoke-test the health service locally**

```bash
just dev
```

Wait until the `server` service in compose reports `gRPC server ready`. In another terminal:

```bash
grpcurl -plaintext -d '{}' localhost:50051 grpc.health.v1.Health/Check
```

Expected output:

```json
{
  "status": "SERVING"
}
```

Tear down dev when satisfied: `Ctrl-C` the `just dev` terminal.

- [ ] **Step 9: Run full test suite + lint**

```bash
just test
just lint
```

Expected: all PASS, no lint errors.

- [ ] **Step 10: Commit**

```bash
git add internal/auth/interceptor.go internal/auth/interceptor_test.go cmd/server/main.go
git commit -m "feat(server): add gRPC Health service and bypass auth for Health/Check"
```

---

### Task 3: Deploy app changes to staging

**Repo:** slowmonster

**Files:** none (operational task)

This task assumes `aws` CLI is configured for the right account and `BASTION_INSTANCE_ID` is either set in env or resolvable from SSM. The bastion is still called "bastion" at this point in the plan; the rename happens in Task 6.

- [ ] **Step 1: Confirm working tree is clean and on `public-exposure` branch**

```bash
cd /home/matt/repos/slowmonster/trees/public-exposure
git status
git rev-parse --abbrev-ref HEAD
```

Expected: clean working tree, branch `public-exposure`.

- [ ] **Step 2: Deploy to staging**

```bash
just deploy staging
```

Expected: build succeeds, S3 upload succeeds, SSM command runs to completion with `Deploy succeeded.` and `Deployed <version> to staging successfully` in the output.

- [ ] **Step 3: Verify HTTP `/healthz` over Tailscale**

```bash
# Replace `<bastion-tailscale-name>` with the Tailscale hostname of the bastion.
curl -v http://<bastion-tailscale-name>:8081/healthz
```

Expected: `HTTP/1.1 200 OK`, body `ok`.

- [ ] **Step 4: Verify gRPC `Health/Check` over Tailscale**

```bash
grpcurl -plaintext -d '{}' <bastion-tailscale-name>:50052 grpc.health.v1.Health/Check
```

Expected: `{"status": "SERVING"}`.

- [ ] **Step 5: Verify the existing functionality still works**

Tail the staging log on the bastion (via SSH over Tailscale) and confirm no panics or repeated errors:

```bash
ssh <bastion-tailscale-name>
sudo tail -f /var/log/slowmonster/staging.log
```

Expected: normal startup logs, then quiescence. Ctrl-C when satisfied.

---

### Task 4: Deploy app changes to prod

**Repo:** slowmonster

**Files:** none (operational task)

- [ ] **Step 1: Deploy to prod**

```bash
just deploy prod
```

Expected: build succeeds, S3 upload succeeds, SSM command runs to completion with `Deployed <version> to prod successfully`.

- [ ] **Step 2: Verify HTTP `/healthz` over Tailscale**

```bash
curl -v http://<bastion-tailscale-name>:8080/healthz
```

Expected: `HTTP/1.1 200 OK`, body `ok`.

- [ ] **Step 3: Verify gRPC `Health/Check` over Tailscale**

```bash
grpcurl -plaintext -d '{}' <bastion-tailscale-name>:50051 grpc.health.v1.Health/Check
```

Expected: `{"status": "SERVING"}`.

- [ ] **Step 4: Verify the prod log is clean**

```bash
ssh <bastion-tailscale-name>
sudo tail -50 /var/log/slowmonster/prod.log
```

Expected: normal startup, no repeated errors. Existing prod traffic (if any) should continue normally.

---

## Phase 2: Bastion → host rename Phase A (infra repo)

### Task 5: Create the infra repo worktree

**Repo:** infra

**Files:**
- Create: `/home/matt/repos/infra/trees/expose-slowmonster/` (new worktree)

- [ ] **Step 1: Create worktree on a new branch off `main`**

```bash
git --git-dir=/home/matt/repos/infra/repo.git \
    worktree add /home/matt/repos/infra/trees/expose-slowmonster \
    -b expose-slowmonster main
```

Expected: `Preparing worktree (new branch 'expose-slowmonster')`.

- [ ] **Step 2: Verify the worktree is set up**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
ls
git status
git branch --show-current
```

Expected: directory contains `README.md`, `justfile`, `loki-forwarder/`, `nutrits/`, `scripts/`, `slowmonster/`, `tf/`. Branch is `expose-slowmonster`. Working tree clean.

- [ ] **Step 3: Confirm terraform state is reachable**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/shared
terraform init
```

Expected: `Terraform has been successfully initialized!`.

```bash
terraform plan
```

Expected: `No changes. Your infrastructure matches the configuration.` (Or zero pending changes — if there are pending changes from previous unmerged work, *stop* and reconcile before continuing.)

Repeat for the slowmonster module:

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform init
terraform plan
```

Expected: `No changes.`

---

### Task 6: Bastion → host rename in `tf/shared/`

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Rename: `tf/shared/bastion.tf` → `tf/shared/host.tf`
- Modify: contents of `tf/shared/host.tf` (rename resource addresses, update tag values)
- Modify: `tf/shared/outputs.tf` (rename output names if any reference `bastion_*` — check first)
- Modify: `tf/shared/variables.tf` (no change expected — verify there are no `bastion_*` variable names)
- Run: `terraform state mv` for each renamed resource

The rename strategy is **resource address only** (terraform-side identifiers) plus tag values. AWS-side `name` attributes on the SG/IAM/SSM resources stay as-is to avoid forced replacement (Phase B, deferred).

- [ ] **Step 1: Inspect existing outputs for any `bastion_*` references**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/shared
grep -n "bastion" outputs.tf variables.tf
```

Note every match — these will need renaming in Step 4.

- [ ] **Step 2: Rename the file**

```bash
git mv tf/shared/bastion.tf tf/shared/host.tf
```

(Use plain `mv` if you prefer; `git mv` keeps history continuity which is nicer for blame.)

- [ ] **Step 3: Edit `tf/shared/host.tf` to rename resource addresses and tag values**

In `tf/shared/host.tf`, do these substitutions throughout the file:

- `resource "aws_security_group" "bastion_sg"` → `resource "aws_security_group" "host_sg"`
- `aws_security_group.bastion_sg.id` → `aws_security_group.host_sg.id`
- `resource "aws_iam_role" "bastion_role"` → `resource "aws_iam_role" "host_role"`
- `aws_iam_role.bastion_role.name` → `aws_iam_role.host_role.name`
- `aws_iam_role.bastion_role.id` → `aws_iam_role.host_role.id`
- `resource "aws_iam_role_policy_attachment" "bastion_ssm"` → `resource "aws_iam_role_policy_attachment" "host_ssm"`
- `resource "aws_iam_role_policy" "bastion_secrets"` → `resource "aws_iam_role_policy" "host_secrets"`
- `resource "aws_iam_instance_profile" "bastion_profile"` → `resource "aws_iam_instance_profile" "host_profile"`
- `aws_iam_instance_profile.bastion_profile.name` → `aws_iam_instance_profile.host_profile.name`
- `resource "aws_instance" "bastion"` → `resource "aws_instance" "host"`
- `aws_instance.bastion.id` → `aws_instance.host.id`
- `resource "aws_ssm_parameter" "bastion_instance_id"` → `resource "aws_ssm_parameter" "host_instance_id"` (note: only the **terraform address** changes; the SSM `name` field `/shared/bastion-instance-id` stays as-is)
- `Name = "${var.project_name}-shared-bastion-sg"` → `Name = "${var.project_name}-shared-host-sg"` (tag value only — the SG's `name` attribute stays "bastion")
- `Name = "${var.project_name}-shared-bastion-role"` → `Name = "${var.project_name}-shared-host-role"` (tag value)
- `Name = "${var.project_name}-shared-bastion"` → `Name = "${var.project_name}-shared-host"` (tag value on the EC2 instance)
- `Name = "${var.project_name}-shared-bastion-tailscale-auth-key"` (in tags) → `Name = "${var.project_name}-shared-host-tailscale-auth-key"`
- `Name = "${var.project_name}-shared-bastion-grafana-loki-config"` (in tags) → `Name = "${var.project_name}-shared-host-grafana-loki-config"`
- Description text references to "bastion" → "host" (e.g., `description = "Security group for shared database bastion host"` → `description = "Security group for shared database host"`)

**Do NOT change** the AWS-side `name` attributes on the SG (`name = "${var.project_name}-shared-bastion-sg"`), the IAM role/policy/profile names, or the SSM parameter `name = "/shared/bastion-instance-id"`. Those are Phase B (deferred).

- [ ] **Step 4: Update `tf/shared/outputs.tf` if it references `bastion_*`**

For any output that references the renamed terraform addresses (e.g., `value = aws_security_group.bastion_sg.id`), update the value reference. Output names themselves (e.g., `output "bastion_security_group_id"`) — leave those alone if other modules reference them. Renaming output *names* would force consumer modules to update too. Plan: keep output names as-is for now; only the value references change.

```bash
grep -n "bastion" tf/shared/outputs.tf
```

For each match where the line is of the form `value = aws_X.bastion_Y...`, update to `value = aws_X.host_Y...`. Leave `output "bastion_..."` lines (the names) alone.

- [ ] **Step 5: Run `terraform state mv` for each renamed resource**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/shared
terraform state mv aws_security_group.bastion_sg aws_security_group.host_sg
terraform state mv aws_iam_role.bastion_role aws_iam_role.host_role
terraform state mv aws_iam_role_policy_attachment.bastion_ssm aws_iam_role_policy_attachment.host_ssm
terraform state mv aws_iam_role_policy.bastion_secrets aws_iam_role_policy.host_secrets
terraform state mv aws_iam_instance_profile.bastion_profile aws_iam_instance_profile.host_profile
terraform state mv aws_instance.bastion aws_instance.host
terraform state mv aws_ssm_parameter.bastion_instance_id aws_ssm_parameter.host_instance_id
```

Expected for each: `Move "aws_X.bastion_Y" to "aws_X.host_Y"` followed by `Successfully moved 1 object(s).`

- [ ] **Step 6: Run `terraform plan` and confirm minimal changes**

```bash
terraform plan
```

Expected: only **in-place** changes for tag values (`tags.Name` updates) and IAM role/policy/SG `description` updates. No resource replacements. If you see `# aws_X.Y must be replaced` anywhere, **stop** — something in the rename hit a forced-replacement field. Investigate before applying.

- [ ] **Step 7: Apply**

```bash
terraform apply
```

Confirm with `yes`. Expected: in-place updates only, no destruction or recreation.

- [ ] **Step 8: Commit**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/shared/host.tf tf/shared/outputs.tf
git rm tf/shared/bastion.tf
git status   # verify only renames + tag/description edits
git commit -m "refactor(shared): rename bastion to host (Phase A — terraform addresses and tags only)"
```

---

### Task 7: Update operational scripts and `BASTION_INSTANCE_ID` env name

**Repo:** infra (worktree `trees/expose-slowmonster`) **and** slowmonster (worktree `trees/public-exposure`)

**Files:**
- Rename in infra repo: `scripts/setup-bastion-for-slowmonster` → `scripts/setup-host-for-slowmonster`
- Modify in slowmonster repo: `scripts/deploy` (rename env override `BASTION_INSTANCE_ID` → `HOST_INSTANCE_ID`)

These two changes are companion edits: the infra script gets renamed; the slowmonster deploy script's env override gets renamed for consistency. Each is a small, independent commit in its own repo.

- [ ] **Step 1: Rename the infra setup script**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git mv scripts/setup-bastion-for-slowmonster scripts/setup-host-for-slowmonster
```

- [ ] **Step 2: Update comments and string values inside the renamed script**

In `scripts/setup-host-for-slowmonster`, replace the four "bastion" references in the header comment and one in the script body:

- `# One-time bastion setup for slowmonster.` → `# One-time host setup for slowmonster.`
- `# Run this after the bastion is (re)created, before the first deploy.` → `# Run this after the host is (re)created, before the first deploy.`
- `# Usage: scripts/setup-bastion <prod|staging|all>` → `# Usage: scripts/setup-host <prod|staging|all>`
- `# Bastion instance ID from SSM (or override with BASTION_INSTANCE_ID env var)` → `# Host instance ID from SSM (or override with HOST_INSTANCE_ID env var)`
- `if [ -n "${BASTION_INSTANCE_ID:-}" ]; then` → `if [ -n "${HOST_INSTANCE_ID:-}" ]; then`
- `instance_id="$BASTION_INSTANCE_ID"` → `instance_id="$HOST_INSTANCE_ID"`
- `echo "==> Setting up bastion ($instance_id) for: $ENVS"` → `echo "==> Setting up host ($instance_id) for: $ENVS"`
- `--comment "slowmonster bastion setup ($ENVS)"` → `--comment "slowmonster host setup ($ENVS)"`

The `/shared/bastion-instance-id` SSM parameter lookup line stays the same — that name is Phase B.

- [ ] **Step 3: Commit the infra repo change**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add scripts/setup-host-for-slowmonster
git status   # verify the rename + edits show as expected
git commit -m "refactor(scripts): rename setup-bastion-for-slowmonster to setup-host-for-slowmonster"
```

- [ ] **Step 4: Update the slowmonster deploy script**

```bash
cd /home/matt/repos/slowmonster/trees/public-exposure
```

In `scripts/deploy`, find the section that resolves the instance ID (around line 50):

```bash
# Bastion instance ID from SSM (or override with BASTION_INSTANCE_ID env var)
if [ -n "${BASTION_INSTANCE_ID:-}" ]; then
  instance_id="$BASTION_INSTANCE_ID"
else
```

Replace with:

```bash
# Host instance ID from SSM (or override with HOST_INSTANCE_ID env var; BASTION_INSTANCE_ID accepted for one release)
if [ -n "${HOST_INSTANCE_ID:-}" ]; then
  instance_id="$HOST_INSTANCE_ID"
elif [ -n "${BASTION_INSTANCE_ID:-}" ]; then
  instance_id="$BASTION_INSTANCE_ID"
else
```

The SSM parameter name `/shared/bastion-instance-id` (a few lines below) stays as-is.

- [ ] **Step 5: Commit the slowmonster repo change**

```bash
git add scripts/deploy
git commit -m "refactor(deploy): accept HOST_INSTANCE_ID env override (BASTION_INSTANCE_ID still works for one release)"
```

---

## Phase 3: Route53 zones (infra repo)

### Task 8: Add cross-module shared outputs

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Modify: `tf/shared/outputs.tf`

The `tf/slowmonster/` module needs to reference the VPC ID, public subnet IDs, and host instance ID via shared remote state. Verify which already exist; add the missing ones.

- [ ] **Step 1: Inspect existing shared outputs**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
grep -E "^output" tf/shared/outputs.tf
```

Note which output names already exist. Three outputs need to be present after this task: `vpc_id`, `public_subnet_ids`, and `host_instance_id`. (`bastion_security_group_id` is assumed to already exist — it's referenced from `tf/slowmonster/security.tf` today.)

- [ ] **Step 2: Append any missing outputs to `tf/shared/outputs.tf`**

For each of the three outputs below, check whether it already exists in `tf/shared/outputs.tf`. If it does, skip it. If it doesn't, append it.

```hcl
output "vpc_id" {
  description = "Shared VPC ID."
  value       = aws_vpc.main.id
}

output "public_subnet_ids" {
  description = "Shared VPC public subnet IDs (one per AZ)."
  value       = aws_subnet.public[*].id
}

output "host_instance_id" {
  description = "EC2 instance ID of the shared host (formerly 'bastion')."
  value       = aws_instance.host.id
}
```

`host_instance_id` is a *new* output added by this work — even if `bastion_instance_id` already exists as an output, leave that one alone and add `host_instance_id` as a separate output. The new `tf/slowmonster/alb.tf` (Task 12) will reference `host_instance_id`. Adding both is fine — `bastion_instance_id` stays for backward compatibility with anything else that might consume it.

- [ ] **Step 3: Plan and apply**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/shared
terraform plan
```

Expected: only output changes (no resource changes).

```bash
terraform apply
```

Confirm with `yes`. Expected: outputs added; state updated.

- [ ] **Step 4: Commit**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/shared/outputs.tf
git commit -m "feat(shared): expose vpc_id, public_subnet_ids, host_instance_id for cross-module use"
```

---

### Task 9: Create Route53 hosted zones

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Create: `tf/slowmonster/dns.tf`

Just the two zones in this task — ALIAS and validation records come later, after the cert and ALB exist.

- [ ] **Step 1: Create `tf/slowmonster/dns.tf`**

```hcl
# Public DNS for slowmonster.
# Two zones: slowmonster.com (web/auth surface) and slowmo.sh (gRPC surface).
# Registrar stays at Namecheap; Route53 hosts the zones.

resource "aws_route53_zone" "slowmonster_com" {
  name = "slowmonster.com."

  tags = {
    Name        = "slowmonster.com"
    Environment = "shared"
    Project     = "slowmonster"
  }
}

resource "aws_route53_zone" "slowmo_sh" {
  name = "slowmo.sh."

  tags = {
    Name        = "slowmo.sh"
    Environment = "shared"
    Project     = "slowmonster"
  }
}

# ALIAS records pointing at the ALB are added in Task 13 once the ALB exists.
# ACM cert validation records are added in Task 11 alongside the cert.
```

- [ ] **Step 2: Plan**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: 2 to add, 0 to change, 0 to destroy. The two `aws_route53_zone` resources.

- [ ] **Step 3: Apply**

```bash
terraform apply
```

Confirm with `yes`.

- [ ] **Step 4: Capture nameservers**

```bash
terraform output -raw slowmonster_com_nameservers 2>/dev/null || \
  aws route53 get-hosted-zone --id $(terraform state show aws_route53_zone.slowmonster_com | grep ' id ' | awk '{print $3}' | tr -d '"') --query 'DelegationSet.NameServers' --output table

aws route53 list-resource-record-sets \
  --hosted-zone-id $(terraform state show aws_route53_zone.slowmonster_com | awk '/^ +id +=/{print $3; exit}' | tr -d '"') \
  --query "ResourceRecordSets[?Type=='NS'].ResourceRecords[].Value" --output table

aws route53 list-resource-record-sets \
  --hosted-zone-id $(terraform state show aws_route53_zone.slowmo_sh | awk '/^ +id +=/{print $3; exit}' | tr -d '"') \
  --query "ResourceRecordSets[?Type=='NS'].ResourceRecords[].Value" --output table
```

Expected: each query returns four AWS nameservers like `ns-1234.awsdns-12.org.`. Save these — you'll paste them into Namecheap in the next task.

- [ ] **Step 5: Commit**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/slowmonster/dns.tf
git commit -m "feat(slowmonster): create Route53 zones for slowmonster.com and slowmo.sh"
```

---

### Task 10: Cutover nameservers at Namecheap (manual)

**Repo:** none (manual external step)

**Files:** none

- [ ] **Step 1: Log into Namecheap and update Custom DNS for both domains**

For `slowmonster.com`:
1. Sign in to Namecheap.
2. Go to *Domain List* → *Manage* on `slowmonster.com`.
3. Under *Nameservers*, choose **Custom DNS**.
4. Paste the four Route53 nameservers from Task 9 Step 4 (one per line, **without** the trailing dot Route53 emits — Namecheap doesn't want it).
5. Save (green checkmark).

Repeat the exact same steps for `slowmo.sh`.

- [ ] **Step 2: Verify NS propagation against a public resolver**

Wait ~5 min, then:

```bash
dig +short NS slowmonster.com @8.8.8.8
dig +short NS slowmo.sh @8.8.8.8
```

Expected: both queries return Route53 nameservers (`ns-XXXX.awsdns-XX.com.`, etc.) once propagation reaches Google DNS. If they still return Namecheap NS (`dns1.registrar-servers.com.`), wait 15 more minutes and retry.

Also verify by querying the Route53 nameservers directly:

```bash
dig +short NS slowmonster.com @ns-XXXX.awsdns-XX.com   # paste one of the AWS NS
```

Expected: the same four Route53 nameservers. (This works immediately — the zones are authoritative on Route53 from the moment they're created, regardless of Namecheap delegation.)

- [ ] **Step 3: Verify SOA serial and that the zones are actually authoritative for the right names**

```bash
dig SOA slowmonster.com @8.8.8.8 +noall +answer
dig SOA slowmo.sh @8.8.8.8 +noall +answer
```

Expected: SOA records returned, MNAME pointing at an AWS nameserver. If the resolver doesn't have the new NS yet, repeat after another wait.

---

## Phase 4: ACM certificate (infra repo)

### Task 11: Create the ACM certificate with DNS validation

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Create: `tf/slowmonster/cert.tf`
- Modify: `tf/slowmonster/dns.tf` (add cert validation records)

- [ ] **Step 1: Create `tf/slowmonster/cert.tf`**

```hcl
# ACM certificate covering all four public hostnames as SANs.
# Single regional cert; ALB serves the right one per request via SNI.

resource "aws_acm_certificate" "public" {
  domain_name = "slowmonster.com"

  subject_alternative_names = [
    "staging.slowmonster.com",
    "slowmo.sh",
    "staging.slowmo.sh",
  ]

  validation_method = "DNS"

  lifecycle {
    create_before_destroy = true
  }

  tags = {
    Name        = "slowmonster-public"
    Environment = "shared"
    Project     = "slowmonster"
  }
}

resource "aws_acm_certificate_validation" "public" {
  certificate_arn         = aws_acm_certificate.public.arn
  validation_record_fqdns = [for r in aws_route53_record.cert_validation : r.fqdn]
}
```

- [ ] **Step 2: Add DNS validation records to `tf/slowmonster/dns.tf`**

Append to `tf/slowmonster/dns.tf` (below the two zones):

```hcl
# DNS validation records for the public ACM cert.
# Each cert SAN gets one CNAME validation record on the matching zone.

locals {
  cert_validation_options = {
    for opt in aws_acm_certificate.public.domain_validation_options :
    opt.domain_name => {
      name   = opt.resource_record_name
      type   = opt.resource_record_type
      record = opt.resource_record_value
      zone_id = (
        endswith(opt.domain_name, "slowmo.sh")
        ? aws_route53_zone.slowmo_sh.zone_id
        : aws_route53_zone.slowmonster_com.zone_id
      )
    }
  }
}

resource "aws_route53_record" "cert_validation" {
  for_each = local.cert_validation_options

  allow_overwrite = true
  name            = each.value.name
  records         = [each.value.record]
  ttl             = 60
  type            = each.value.type
  zone_id         = each.value.zone_id
}
```

- [ ] **Step 3: Plan**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: 1 cert + 4 validation records + 1 cert-validation = **6 to add**, 0 to change, 0 to destroy.

- [ ] **Step 4: Apply**

```bash
terraform apply
```

Confirm with `yes`. Expected: cert request issued, validation records created, then `aws_acm_certificate_validation.public` blocks until ACM confirms validation. This typically completes in 30s to a few minutes after DNS propagation. If it hangs more than ~10 minutes, check that DNS for the validation CNAME resolves: `dig +short <validation_fqdn>`.

- [ ] **Step 5: Verify cert is `ISSUED`**

```bash
aws acm list-certificates --region us-east-1 \
  --query "CertificateSummaryList[?DomainName=='slowmonster.com'].[CertificateArn,Status]" \
  --output table
```

Expected: status `ISSUED`.

- [ ] **Step 6: Commit**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/slowmonster/cert.tf tf/slowmonster/dns.tf
git commit -m "feat(slowmonster): provision ACM cert for public hostnames with DNS validation"
```

---

## Phase 5: ALB and routing (infra repo)

### Task 12: Create ALB, target groups, listener, and listener rules

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Create: `tf/slowmonster/alb.tf`

- [ ] **Step 1: Create `tf/slowmonster/alb.tf`**

```hcl
# Internet-facing ALB fronting slowmonster.
# Single listener on :443 with the multi-SAN ACM cert.
# Host-header rules route to four target groups, each pointing at the host
# instance on a different port (HTTP/HTTPS for prod/staging web, gRPC for
# prod/staging API).

resource "aws_security_group" "alb" {
  name        = "slowmonster-alb"
  description = "Security group for the slowmonster public ALB"
  vpc_id      = data.terraform_remote_state.shared.outputs.vpc_id

  ingress {
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
    ipv6_cidr_blocks = ["::/0"]
    description = "HTTP from the world (redirected to HTTPS)"
  }

  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
    ipv6_cidr_blocks = ["::/0"]
    description = "HTTPS from the world"
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
    description = "Egress to ALB targets and AWS APIs"
  }

  tags = {
    Name    = "slowmonster-alb"
    Project = "slowmonster"
  }
}

resource "aws_lb" "public" {
  name               = "slowmonster-public"
  internal           = false
  load_balancer_type = "application"
  security_groups    = [aws_security_group.alb.id]
  subnets            = data.terraform_remote_state.shared.outputs.public_subnet_ids

  ip_address_type            = "dualstack"
  drop_invalid_header_fields = true

  tags = {
    Name    = "slowmonster-public"
    Project = "slowmonster"
  }
}

# --- Target groups ---

resource "aws_lb_target_group" "prod_http" {
  name        = "slowmonster-prod-http"
  port        = 8080
  protocol    = "HTTP"
  target_type = "instance"
  vpc_id      = data.terraform_remote_state.shared.outputs.vpc_id

  health_check {
    path                = "/healthz"
    matcher             = "200"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Project     = "slowmonster"
    Environment = "prod"
  }
}

resource "aws_lb_target_group" "stg_http" {
  name        = "slowmonster-stg-http"
  port        = 8081
  protocol    = "HTTP"
  target_type = "instance"
  vpc_id      = data.terraform_remote_state.shared.outputs.vpc_id

  health_check {
    path                = "/healthz"
    matcher             = "200"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Project     = "slowmonster"
    Environment = "staging"
  }
}

resource "aws_lb_target_group" "prod_grpc" {
  name             = "slowmonster-prod-grpc"
  port             = 50051
  protocol         = "HTTP"
  protocol_version = "GRPC"
  target_type      = "instance"
  vpc_id           = data.terraform_remote_state.shared.outputs.vpc_id

  health_check {
    path                = "/grpc.health.v1.Health/Check"
    matcher             = "0"   # gRPC status code 0 (OK / SERVING)
    protocol            = "HTTP"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Project     = "slowmonster"
    Environment = "prod"
  }
}

resource "aws_lb_target_group" "stg_grpc" {
  name             = "slowmonster-stg-grpc"
  port             = 50052
  protocol         = "HTTP"
  protocol_version = "GRPC"
  target_type      = "instance"
  vpc_id           = data.terraform_remote_state.shared.outputs.vpc_id

  health_check {
    path                = "/grpc.health.v1.Health/Check"
    matcher             = "0"
    protocol            = "HTTP"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Project     = "slowmonster"
    Environment = "staging"
  }
}

# --- Target attachments ---

resource "aws_lb_target_group_attachment" "prod_http" {
  target_group_arn = aws_lb_target_group.prod_http.arn
  target_id        = data.terraform_remote_state.shared.outputs.host_instance_id
  port             = 8080
}

resource "aws_lb_target_group_attachment" "stg_http" {
  target_group_arn = aws_lb_target_group.stg_http.arn
  target_id        = data.terraform_remote_state.shared.outputs.host_instance_id
  port             = 8081
}

resource "aws_lb_target_group_attachment" "prod_grpc" {
  target_group_arn = aws_lb_target_group.prod_grpc.arn
  target_id        = data.terraform_remote_state.shared.outputs.host_instance_id
  port             = 50051
}

resource "aws_lb_target_group_attachment" "stg_grpc" {
  target_group_arn = aws_lb_target_group.stg_grpc.arn
  target_id        = data.terraform_remote_state.shared.outputs.host_instance_id
  port             = 50052
}

# --- Listeners ---

resource "aws_lb_listener" "https" {
  load_balancer_arn = aws_lb.public.arn
  port              = 443
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = aws_acm_certificate_validation.public.certificate_arn

  default_action {
    type = "fixed-response"

    fixed_response {
      content_type = "text/plain"
      message_body = "not found"
      status_code  = "404"
    }
  }

  tags = {
    Project = "slowmonster"
  }
}

resource "aws_lb_listener" "http_redirect" {
  load_balancer_arn = aws_lb.public.arn
  port              = 80
  protocol          = "HTTP"

  default_action {
    type = "redirect"

    redirect {
      port        = "443"
      protocol    = "HTTPS"
      status_code = "HTTP_301"
    }
  }

  tags = {
    Project = "slowmonster"
  }
}

# --- Listener rules (host-header routing) ---

resource "aws_lb_listener_rule" "prod_http" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 100

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.prod_http.arn
  }

  condition {
    host_header {
      values = ["slowmonster.com"]
    }
  }
}

resource "aws_lb_listener_rule" "stg_http" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 110

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.stg_http.arn
  }

  condition {
    host_header {
      values = ["staging.slowmonster.com"]
    }
  }
}

resource "aws_lb_listener_rule" "prod_grpc" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 120

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.prod_grpc.arn
  }

  condition {
    host_header {
      values = ["slowmo.sh"]
    }
  }
}

resource "aws_lb_listener_rule" "stg_grpc" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 130

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.stg_grpc.arn
  }

  condition {
    host_header {
      values = ["staging.slowmo.sh"]
    }
  }
}
```

- [ ] **Step 2: Plan**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: 1 SG + 1 ALB + 4 TGs + 4 attachments + 2 listeners + 4 rules = **16 to add**, 0 to change, 0 to destroy.

**Do not apply yet.** Targets will be unhealthy until Task 13 opens the host SG ingress.

- [ ] **Step 3: Commit**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/slowmonster/alb.tf
git commit -m "feat(slowmonster): add ALB, target groups, listener, and host-header rules"
```

---

### Task 13: Open host SG ingress from the ALB SG

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Modify: `tf/slowmonster/security.tf`

The existing `tf/slowmonster/security.tf` has Tailscale ingress rules for :50051 and :50052. Append four new rules for ingress from the ALB SG on :8080, :8081, :50051, :50052. Keep the Tailscale rules as a fallback.

- [ ] **Step 1: Append ALB ingress rules to `tf/slowmonster/security.tf`**

```hcl
# Allow ALB to reach slowmonster on the four app ports.
# These coexist with the existing Tailscale gRPC ingress rules; we keep
# both paths for now and remove the Tailscale rules later if desired.

resource "aws_security_group_rule" "alb_to_prod_http" {
  type                     = "ingress"
  from_port                = 8080
  to_port                  = 8080
  protocol                 = "tcp"
  source_security_group_id = aws_security_group.alb.id
  security_group_id        = data.terraform_remote_state.shared.outputs.bastion_security_group_id
  description              = "slowmonster prod HTTP from ALB"
}

resource "aws_security_group_rule" "alb_to_stg_http" {
  type                     = "ingress"
  from_port                = 8081
  to_port                  = 8081
  protocol                 = "tcp"
  source_security_group_id = aws_security_group.alb.id
  security_group_id        = data.terraform_remote_state.shared.outputs.bastion_security_group_id
  description              = "slowmonster staging HTTP from ALB"
}

resource "aws_security_group_rule" "alb_to_prod_grpc" {
  type                     = "ingress"
  from_port                = 50051
  to_port                  = 50051
  protocol                 = "tcp"
  source_security_group_id = aws_security_group.alb.id
  security_group_id        = data.terraform_remote_state.shared.outputs.bastion_security_group_id
  description              = "slowmonster prod gRPC from ALB"
}

resource "aws_security_group_rule" "alb_to_stg_grpc" {
  type                     = "ingress"
  from_port                = 50052
  to_port                  = 50052
  protocol                 = "tcp"
  source_security_group_id = aws_security_group.alb.id
  security_group_id        = data.terraform_remote_state.shared.outputs.bastion_security_group_id
  description              = "slowmonster staging gRPC from ALB"
}
```

These rules reference `data.terraform_remote_state.shared.outputs.bastion_security_group_id` — the existing output name in `tf/shared/outputs.tf`, kept as-is per Task 6 to avoid breaking the existing `tf/slowmonster/security.tf` references. Only the *value* (terraform address) inside that output was updated in Task 6, not the output name.

- [ ] **Step 2: Plan**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: previous 16 + 4 new ingress rules = **20 to add**, 0 to change, 0 to destroy.

- [ ] **Step 3: Commit (don't apply yet — apply happens in Task 15 with all routing live)**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/slowmonster/security.tf
git commit -m "feat(slowmonster): allow ALB to reach host on slowmonster app ports"
```

---

### Task 14: Add ALIAS records pointing at the ALB

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Modify: `tf/slowmonster/dns.tf`

- [ ] **Step 1: Append ALIAS records to `tf/slowmonster/dns.tf`**

```hcl
# Apex and staging-subdomain ALIAS records → ALB.
# IPv4 (A) and IPv6 (AAAA) for each.

resource "aws_route53_record" "slowmonster_com_a" {
  zone_id = aws_route53_zone.slowmonster_com.zone_id
  name    = "slowmonster.com"
  type    = "A"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "slowmonster_com_aaaa" {
  zone_id = aws_route53_zone.slowmonster_com.zone_id
  name    = "slowmonster.com"
  type    = "AAAA"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "staging_slowmonster_com_a" {
  zone_id = aws_route53_zone.slowmonster_com.zone_id
  name    = "staging.slowmonster.com"
  type    = "A"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "staging_slowmonster_com_aaaa" {
  zone_id = aws_route53_zone.slowmonster_com.zone_id
  name    = "staging.slowmonster.com"
  type    = "AAAA"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "slowmo_sh_a" {
  zone_id = aws_route53_zone.slowmo_sh.zone_id
  name    = "slowmo.sh"
  type    = "A"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "slowmo_sh_aaaa" {
  zone_id = aws_route53_zone.slowmo_sh.zone_id
  name    = "slowmo.sh"
  type    = "AAAA"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "staging_slowmo_sh_a" {
  zone_id = aws_route53_zone.slowmo_sh.zone_id
  name    = "staging.slowmo.sh"
  type    = "A"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "staging_slowmo_sh_aaaa" {
  zone_id = aws_route53_zone.slowmo_sh.zone_id
  name    = "staging.slowmo.sh"
  type    = "AAAA"

  alias {
    name                   = aws_lb.public.dns_name
    zone_id                = aws_lb.public.zone_id
    evaluate_target_health = false
  }
}
```

- [ ] **Step 2: Plan**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: previous 20 + 8 alias records = **28 to add**, 0 to change, 0 to destroy.

- [ ] **Step 3: Commit (still not applying yet — apply in Task 15)**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add tf/slowmonster/dns.tf
git commit -m "feat(slowmonster): add public DNS ALIAS records pointing at ALB"
```

---

### Task 15: Apply the full ALB + SG + DNS stack

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:** none (terraform apply only)

- [ ] **Step 1: Final plan review**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster/tf/slowmonster
terraform plan
```

Expected: **28 to add**, 0 to change, 0 to destroy. Skim through the plan output and confirm the resources are the ones you wrote in Tasks 12–14: SG, ALB, 4 TGs, 4 attachments, 2 listeners, 4 listener rules, 4 ingress rules, 8 ALIAS records.

- [ ] **Step 2: Apply**

```bash
terraform apply
```

Confirm with `yes`. Expected: ~3–5 minutes. The ALB takes the longest. ALIAS records resolve immediately once created.

- [ ] **Step 3: Wait for target groups to report healthy**

```bash
# List target groups for our ALB
aws elbv2 describe-target-groups \
  --query "TargetGroups[?starts_with(TargetGroupName, 'slowmonster-')].[TargetGroupName,TargetGroupArn]" \
  --output table
```

For each ARN, check health:

```bash
for tg_name in slowmonster-prod-http slowmonster-stg-http slowmonster-prod-grpc slowmonster-stg-grpc; do
  arn=$(aws elbv2 describe-target-groups --names "$tg_name" --query 'TargetGroups[0].TargetGroupArn' --output text)
  echo "=== $tg_name ==="
  aws elbv2 describe-target-health --target-group-arn "$arn" \
    --query 'TargetHealthDescriptions[].[Target.Id,TargetHealth.State,TargetHealth.Reason,TargetHealth.Description]' --output table
done
```

Expected: each TG reports `healthy` for the host's instance ID. May take 60–90s after apply for the first health check pass to flip from `initial` to `healthy`. If a TG stays `unhealthy`, see troubleshooting below.

**Troubleshooting:** if a TG stays `unhealthy` past a few minutes:
- HTTP TG: SSH the host, `curl -v http://localhost:8080/healthz` (or :8081) to confirm the endpoint responds. If it doesn't, the app deploy from Phase 1 didn't take.
- gRPC TG: `grpcurl -plaintext -d '{}' localhost:50051 grpc.health.v1.Health/Check` from the host. If that fails, the gRPC Health service isn't registered.
- Either: confirm the ALB SG's egress and the host SG's ingress allow the right ports between the two. Run `aws ec2 describe-security-group-rules --filters Name=group-id,Values=<host-sg-id>` to inspect.

---

### Task 16: End-to-end verification of all four hostnames

**Repo:** none (verification only)

**Files:** none

- [ ] **Step 1: Verify DNS resolves to the ALB for all four hostnames**

```bash
for h in slowmonster.com staging.slowmonster.com slowmo.sh staging.slowmo.sh; do
  echo "=== $h ==="
  dig +short A "$h" @8.8.8.8
done
```

Expected: each returns one or more public IPv4s (the ALB's IPs).

- [ ] **Step 2: Verify HTTPS health endpoints**

```bash
curl -v --resolve slowmonster.com:443:$(dig +short slowmonster.com @8.8.8.8 | head -1) \
  https://slowmonster.com/healthz

curl -v --resolve staging.slowmonster.com:443:$(dig +short staging.slowmonster.com @8.8.8.8 | head -1) \
  https://staging.slowmonster.com/healthz
```

Expected: `HTTP/2 200`, body `ok`, valid certificate chain (`subject: CN=slowmonster.com`, `subject alternative names: ..., staging.slowmonster.com, ...`).

- [ ] **Step 3: Verify gRPC health endpoints**

```bash
grpcurl -d '{}' slowmo.sh:443 grpc.health.v1.Health/Check
grpcurl -d '{}' staging.slowmo.sh:443 grpc.health.v1.Health/Check
```

Expected: `{"status": "SERVING"}` on each. Note: no `-plaintext` flag — public endpoints are TLS.

- [ ] **Step 4: Browser smoke test for the web UI**

Open `https://slowmonster.com/login` in a browser. Verify the login page renders and the cert is valid (browser shows the lock icon). Don't log in yet — cookies are still non-Secure until Task 17.

Also try `https://staging.slowmonster.com/login`.

- [ ] **Step 5: End-to-end CLI test against the public gRPC endpoint**

Update your local slowmo config (`$XDG_CONFIG_HOME/slowmo/config.yaml` or `~/.config/slowmo/config.yaml`) to point at the public endpoint:

```yaml
api_url: slowmo.sh
api_port: 443
api_skip_tls: false
```

Then exercise an authed call (login first if you don't have a fresh token):

```bash
slowmo login            # uses your existing flow
slowmo report today     # or any read command
```

Expected: completes without TLS or routing errors. Revert your config back to whatever you had before (or leave it pointed at the public endpoint if you prefer).

---

## Phase 6: Cookies-secure cutover (infra repo + bastion)

### Task 17: Update setup script and flip `cookies_secure=true` in env files

**Repo:** infra (worktree `trees/expose-slowmonster`)

**Files:**
- Modify: `scripts/setup-host-for-slowmonster`

The script writes `prod.env` and `staging.env` on the host. We need it to include `SLOWMOSRV_COOKIES_SECURE=true` so subsequent setup runs produce env files with the flag set.

- [ ] **Step 1: Edit `scripts/setup-host-for-slowmonster` to add `SLOWMOSRV_COOKIES_SECURE=true` to env files**

In the `cat > $DIR/$ENV.env` heredoc (around the middle of the script — search for `SLOWMOSRV_GRPC_PORT=$GRPC_PORT`), add a line for `SLOWMOSRV_COOKIES_SECURE`:

```bash
  cat > $DIR/$ENV.env <<EOF
SLOWMOSRV_GRPC_PORT=$GRPC_PORT
SLOWMOSRV_HTTP_PORT=$HTTP_PORT
SLOWMOSRV_DB_HOST=$DB_HOST
SLOWMOSRV_DB_PORT=$DB_PORT
SLOWMOSRV_DB_DBNAME=$DB_NAME
SLOWMOSRV_DB_USER=$DB_USER
SLOWMOSRV_DB_PASSWORD=$DB_PASS
SLOWMOSRV_DB_SSLMODE=require
SLOWMOSRV_DB_SCHEMA=$DB_SCHEMA
SLOWMOSRV_PRIVATE_KEY_FILE=$DIR/keys/$ENV-private.pem
SLOWMOSRV_PUBLIC_KEY_FILE=$DIR/keys/$ENV-public.pem
SLOWMOSRV_COOKIES_SECURE=true
EOF
```

- [ ] **Step 2: Re-run the setup script against the host**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
./scripts/setup-host-for-slowmonster all
```

Expected: SSM command runs to completion with `Setup succeeded.` Output includes `-> Wrote $DIR/$ENV.env and JWT keys` for both environments. The script is idempotent (it `ALTER USER ... WITH PASSWORD` on existing users and overwrites env files), so re-running it is safe.

- [ ] **Step 3: Restart slowmonster services on the host**

The setup script doesn't restart the services on its own. Restart via SSM:

```bash
instance_id=$(aws ssm get-parameter --name /shared/bastion-instance-id --query 'Parameter.Value' --output text)

aws ssm send-command \
  --instance-ids "$instance_id" \
  --document-name "AWS-RunShellScript" \
  --comment "Restart slowmonster after cookies_secure flip" \
  --parameters 'commands=["systemctl restart slowmonster@prod slowmonster@staging","sleep 2","systemctl is-active slowmonster@prod slowmonster@staging"]' \
  --query 'Command.CommandId' --output text
```

Note the command ID. Wait ~10s, then:

```bash
aws ssm get-command-invocation --command-id "<command-id>" --instance-id "$instance_id" \
  --query '[Status,StandardOutputContent]' --output text
```

Expected: `Success` and stdout of `active\nactive`.

- [ ] **Step 4: Verify auth still works in a browser via HTTPS**

Open `https://slowmonster.com/login`, log in with an existing account. Verify:
- Login succeeds.
- Subsequent navigation works (cookie is being sent back).
- In browser devtools, the auth cookie has the `Secure` attribute.

Also do the same for `https://staging.slowmonster.com/login`.

- [ ] **Step 5: Commit the script update**

```bash
cd /home/matt/repos/infra/trees/expose-slowmonster
git add scripts/setup-host-for-slowmonster
git commit -m "feat(scripts): set SLOWMOSRV_COOKIES_SECURE=true on the host now that public HTTPS is live"
```

---

## Phase 7: Wrap-up

### Task 18: Final verification and merge readiness

**Repo:** both

**Files:** none

- [ ] **Step 1: Run final smoke tests**

Re-run the verification commands from Task 16 once more to confirm nothing regressed during Phase 6:

```bash
for h in slowmonster.com staging.slowmonster.com; do
  echo "=== $h ==="
  curl -sI "https://$h/healthz" | head -3
done

for h in slowmo.sh staging.slowmo.sh; do
  echo "=== $h ==="
  grpcurl -d '{}' "$h:443" grpc.health.v1.Health/Check
done
```

Expected: 200 on the HTTP endpoints, `SERVING` on the gRPC endpoints.

- [ ] **Step 2: Capture a deployment record**

Optionally, append a one-line entry to a deploy log (e.g., a `CHANGELOG.md` or a wiki page if you keep one) noting the cutover date, version, and who applied. Skip if you don't keep one.

- [ ] **Step 3: Push branches**

```bash
cd /home/matt/repos/slowmonster/trees/public-exposure
git push -u origin public-exposure

cd /home/matt/repos/infra/trees/expose-slowmonster
git push -u origin expose-slowmonster
```

- [ ] **Step 4: Merge to main when ready**

For each repo, fast-forward merge to `main` and push (or open PRs and merge through the host UI, whichever your workflow uses). Sourcehut's `srht-merge` or local `git merge --ff-only` both work.

```bash
# slowmonster
cd /home/matt/repos/slowmonster/trees/public-exposure
git push origin public-exposure:main

# infra
cd /home/matt/repos/infra/trees/expose-slowmonster
git push origin expose-slowmonster:main
```

(Or whatever your normal merge flow is — direct push to main works on git.sr.ht if you have permissions.)

- [ ] **Step 5: Clean up worktrees (optional)**

```bash
git --git-dir=/home/matt/repos/slowmonster/repo.git worktree remove /home/matt/repos/slowmonster/trees/public-exposure
git --git-dir=/home/matt/repos/infra/repo.git worktree remove /home/matt/repos/infra/trees/expose-slowmonster
```

---

## Deferred follow-ups (not part of this plan)

These are noted in the spec as out of scope; capture them as future work:

- **Phase B of bastion → host rename.** Forced-replacement renames of the host SG `name`, IAM role/policy/profile names, and the SSM parameter `/shared/bastion-instance-id`. Plan a maintenance window when convenient.
- **Drop the existing Tailscale gRPC ingress rules** in `tf/slowmonster/security.tf`. Once the public path has been the primary route for a while.
- **AWS WAF** in front of the ALB if internet noise becomes an issue.
- **CloudFront** in front of the ALB for edge caching, if/when the web frontend has cacheable static assets that justify it.
- **The `passkey-auth` branch.** With `slowmonster.com` and `staging.slowmonster.com` now real public hosts, the passkey-auth branch can land on its normal cadence.

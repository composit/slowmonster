# Public Exposure of Slowmonster at slowmonster.com and slowmo.sh

## Goal

Expose the existing slowmonster server (HTTP web frontend and gRPC API)
publicly via two domains: `slowmonster.com` for the human-facing surface
and `slowmo.sh` for the gRPC surface, with both `prod` and `staging`
environments reachable from the internet over TLS. The work stays
within the existing single-host (currently called *bastion*) deployment
model — no re-platforming.

## Motivation

Slowmonster today is reachable only over Tailscale: the shared bastion's
security group ingresses on :22, :50051, and :50052 are restricted to
the Tailscale CIDR `100.64.0.0/10`. The web frontend, gRPC API, and
slowmo CLI all assume direct or Tailscale-network access. Two things
follow from that:

1. The `passkey-auth` branch's prod design depends on a real public
   `slowmonster.com` host (WebAuthn RPID, `Secure` cookies, the
   device-code `/activate` page, the `/oauth/*` HTTP endpoints). It
   cannot land in prod until the public surface exists. This work is the
   prerequisite that unblocks it.
2. Operationally, requiring everyone (humans and the slowmo CLI) to be
   on Tailscale is a friction point that's appropriate for early days
   but limiting beyond them.

The split between `slowmonster.com` (web/auth) and `slowmo.sh`
(gRPC API) mirrors how the system actually decomposes: one domain is
the human face, the other the machine face.

## Scope

**In scope:**

- A single internet-facing AWS ALB in the shared VPC's public subnets,
  terminating TLS on :443 with an ACM-issued multi-SAN certificate.
- Four Route53 ALIAS records (apex + `staging.` for each of two zones)
  pointing at the ALB; two new Route53 hosted zones for
  `slowmonster.com.` and `slowmo.sh.`; one-time NS cutover at Namecheap
  (registrar stays Namecheap, DNS hosting moves to Route53).
- ALB host-header routing to four target groups, each pointing at a
  different port on the existing host instance: prod HTTP (:8080),
  staging HTTP (:8081), prod gRPC (:50051), staging gRPC (:50052).
- Three small app additions: an HTTP `/healthz` endpoint, the standard
  `grpc.health.v1.Health` service, and the `noAuth` allowlist entry for
  `Health/Check`. Plus flipping `cookies_secure=true` in prod and
  staging env files once the public path is live.
- A *cosmetic* rename in the infra repo from "bastion" to "host" for
  the shared instance, scoped to terraform resource names, file names,
  tag values, and deploy script names — explicitly **not** including
  the AWS-side identifier renames (security group `name`, IAM role
  `name`, SSM parameter path) that would force replacement.

**Out of scope:**

- AWS WAF, CloudFront, geo-restriction, or any layer in front of the
  ALB. Easy to add later as a strict superset of this design.
- End-to-end TLS (re-encrypting between ALB and the host). ALB
  termination only; ALB-to-target traffic is HTTP/2 cleartext over the
  VPC.
- Phase B of the bastion → host rename: forced-replacement renames of
  the security group, IAM role/policy/profile, and SSM parameter
  `/shared/bastion-instance-id`. Deferred indefinitely; AWS-side
  identifiers can keep saying "bastion" without affecting anything.
- Removing the existing Tailscale gRPC ingress rules
  (`tf/slowmonster/security.tf`). Stays in place as a fallback after
  cutover; drop later when comfortable.
- Multi-instance / horizontal scaling of slowmonster. Single-host model
  preserved — the passkey design's in-memory rate limiters and WebAuthn
  session store remain correct as documented there.
- Slowmo CLI default config changes. Operators update their local
  `slowmo` config to point at `slowmo.sh:443` when they want the public
  endpoint instead of Tailscale; not part of this work.
- The passkey-auth branch itself. It stays dev/staging-only until this
  lands; landing it is a separate follow-up.

## Architecture

```
Browsers ─┐                                          ┌─ TG: host:8080  (slowmonster@prod  HTTP)
          │                                          ├─ TG: host:8081  (slowmonster@staging HTTP)
slowmo ───┼─► ALB :443 ─ host header routing ───────►├─ TG: host:50051 (slowmonster@prod  gRPC)
          │   (ACM cert w/ 4 SANs, SNI)              └─ TG: host:50052 (slowmonster@staging gRPC)

  slowmonster.com         → prod HTTP  (:8080)
  staging.slowmonster.com → stg  HTTP  (:8081)
  slowmo.sh               → prod gRPC  (:50051)
  staging.slowmo.sh       → stg  gRPC  (:50052)
```

A single ALB terminates TLS and host-routes to four target groups, each
attached to the existing host's instance ID at a different port. Cert is
a single multi-SAN ACM cert covering all four hostnames, attached to
the listener. gRPC target groups use `protocol_version = "HTTP2"` and
HTTP target groups use `HTTP1`. ALB-to-target traffic is HTTP/2
cleartext over the VPC.

The host's existing Tailscale-only ingress on :22 stays untouched.
New ALB→host ingress rules allow :8080 / :8081 / :50051 / :50052 only
from the new ALB security group, not from `0.0.0.0/0`.

## Networking, DNS, certs

### Route53

- Two new public hosted zones: `slowmonster.com.` and `slowmo.sh.`.
- Apex `A` and `AAAA` ALIAS records on each zone → ALB's regional
  alias target.
- `staging.slowmonster.com` and `staging.slowmo.sh` ALIAS records → the
  same ALB.
- One-time NS cutover at Namecheap: replace the four "Custom DNS"
  entries on each domain with the four Route53 nameservers from the new
  zones. Propagation typically 30 min to a few hours given the default
  Namecheap TTL.
- Both domains are unused at Namecheap today (no MX, no website, no
  TXT) so the NS flip has no live impact during propagation.

### ACM certificate

- One regional ACM cert with all four hostnames as SANs:
  `slowmonster.com`, `staging.slowmonster.com`, `slowmo.sh`,
  `staging.slowmo.sh`.
- DNS validation via Route53. Each domain validation option becomes an
  `aws_route53_record` resource; `aws_acm_certificate_validation`
  blocks until validation completes.
- Cert is attached to the listener by ARN; ALB serves the right cert
  per request via SNI automatically.

### ALB

- Internet-facing, two AZs, deployed into `aws_subnet.public` (the same
  subnets the host is in).
- Listeners:
  - `:443` HTTPS, default action returns 404 ("not found") so unmapped
    Host headers don't accidentally route somewhere.
  - Optional `:80` HTTP listener that hard-redirects to `:443`.
- Four host-header rules → four target groups:

  | Rule (Host header)         | Target group           | Target       | Protocol version |
  |----------------------------|------------------------|--------------|------------------|
  | `slowmonster.com`          | `slowmonster-prod-http`| host:8080    | HTTP/1.1         |
  | `staging.slowmonster.com`  | `slowmonster-stg-http` | host:8081    | HTTP/1.1         |
  | `slowmo.sh`                | `slowmonster-prod-grpc`| host:50051   | HTTP/2 (gRPC)    |
  | `staging.slowmo.sh`        | `slowmonster-stg-grpc` | host:50052   | HTTP/2 (gRPC)    |

- Health checks:
  - HTTP TGs: `GET /healthz`, expect 200.
  - gRPC TGs: gRPC health check protocol against `grpc.health.v1.Health/Check`,
    expect `SERVING`.
- Target attachment: instance-target type, attaching the host's
  instance ID. Each TG has a single target — fine because there's a
  single host.

### Security groups

- New `alb_sg`: ingress :80 + :443 from `0.0.0.0/0` and `::/0`; egress
  to host SG on the four app ports.
- New ingress rules on the existing host SG (referenced from shared
  state): allow each of :8080 / :8081 / :50051 / :50052 from `alb_sg`.
  Tailscale ingress on :22 untouched.
- Existing `tf/slowmonster/security.tf` rules that ingress :50051 /
  :50052 from Tailscale CIDR stay in place as a fallback — out-of-scope
  to remove in this work.

## App-side changes

Three additions to slowmonster, all small.

### 1. HTTP `/healthz`

In `web/server.go`, register `GET /healthz` on the existing `http.ServeMux`
*before* any auth-requiring handler chain so it bypasses auth. Return
`200 OK` with body `ok`. No DB check — the LB only needs to know the
process is up. Tests live in `web/handlers_test.go` next to the other
handler tests.

### 2. gRPC `Health` service

In `cmd/server/main.go`, register the standard health service:

```go
import "google.golang.org/grpc/health"
import healthpb "google.golang.org/grpc/health/grpc_health_v1"

healthSrv := health.NewServer()
healthpb.RegisterHealthServer(grpcServer, healthSrv)
healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
```

In `internal/auth/interceptor.go`'s `noAuth` allowlist, add
`/grpc.health.v1.Health/Check` so the LB's health probe is not
challenged for a JWT.

### 3. `cookies_secure` flag flipped per environment

The `SLOWMOSRV_COOKIES_SECURE` env var is already wired through viper
to `web.Config.CookiesSecure`. Update the infra repo's
`scripts/setup-bastion-for-slowmonster` (renamed to
`scripts/setup-host-for-slowmonster` as part of the rename work — see
*Bastion → host rename* below) so prod and staging env files include
`SLOWMOSRV_COOKIES_SECURE=true`. Flipping the flag must happen **after**
the public HTTPS path is live; otherwise Tailscale browser users on
plain HTTP lose their auth cookie.

### What's explicitly NOT changing

- Slowmo CLI config (`api_url`, `api_port`, `api_skip_tls`).
- Anything in `internal/auth/`, `internal/webauthn/`, `web/passkeys.go`,
  CSRF middleware, or the cookie code paths.
- The deploy script `scripts/deploy` (only the `BASTION_INSTANCE_ID`
  env override is renamed; the deploy mechanism is unchanged).

## Terraform & repo layout

This work spans two repos:

- **slowmonster repo** (`git.sr.ht/~mr_mattr/slowmonster`) — the app
  itself. Holds `cmd/server/`, `web/`, `internal/auth/`,
  `scripts/deploy` (build + S3 + SSM deploy), and Go tests.
- **infra repo** (`git.sr.ht/~mr_mattr/infra`) — terraform under
  `tf/shared/` and `tf/slowmonster/`, plus
  `scripts/setup-bastion-for-slowmonster` (one-time host setup via SSM)
  and the slowmonster systemd unit.

All new infrastructure resources live in the existing `tf/slowmonster/`
module of the infra repo. New files:

- **`tf/slowmonster/alb.tf`** — `aws_lb`, `aws_lb_listener` on :443
  (and optional :80 redirect), four `aws_lb_target_group`s, four
  `aws_lb_listener_rule`s, four `aws_lb_target_group_attachment`s
  pointing at the host's instance ID. New
  `aws_security_group "alb"` with public ingress on 80/443 and egress
  to the four app ports.
- **`tf/slowmonster/dns.tf`** — two `aws_route53_zone`s
  (`slowmonster.com.`, `slowmo.sh.`), four ALIAS A records and four
  ALIAS AAAA records (apex + `staging.` for each), all pointing at the
  ALB.
- **`tf/slowmonster/cert.tf`** — single `aws_acm_certificate` with the
  four SANs, the DNS validation `aws_route53_record`s, and an
  `aws_acm_certificate_validation`.
- **`tf/slowmonster/security.tf`** (modify) — add ingress rules to the
  host SG (referenced from shared state) for each of :8080 / :8081 /
  :50051 / :50052 from the new `alb_sg`. Keep the existing Tailscale
  gRPC ingress rules.

Shared outputs to add to `tf/shared/outputs.tf` if not already present:
`vpc_id`, `public_subnet_ids`, `bastion_instance_id` (also exists as
SSM parameter; a terraform output is more direct for cross-module
references).

### Bastion → host rename (Phase A only)

Phase A is the cosmetic, free-of-resource-churn rename. Phase B
(forced-replacement renames) is explicitly deferred — see *Out of scope*.

Phase A changes, all using `terraform state mv` to avoid recreation:

- `tf/shared/bastion.tf` → `tf/shared/host.tf`.
- Resource addresses: `aws_instance.bastion` → `aws_instance.host`,
  `aws_security_group.bastion_sg` → `aws_security_group.host_sg`, etc.
- Tag `Name` values changed from `${var.project_name}-shared-bastion*`
  to `${var.project_name}-shared-host*` (in-place — tags are not
  identifiers).
- IAM role/policy/profile *descriptions* (not `name`s) updated.
- Infra repo's `scripts/setup-bastion-for-slowmonster` →
  `scripts/setup-host-for-slowmonster`.
- Slowmonster repo's `scripts/deploy`: rename the `BASTION_INSTANCE_ID`
  env override to `HOST_INSTANCE_ID`. Soft transition: continue
  accepting the old name for one release if you want, then drop.
- Doc and comment updates throughout both repos.

After Phase A, the *code* refers to "host" everywhere; AWS-side names
(SG `name`, IAM `name`s, SSM parameter path) keep saying "bastion"
indefinitely.

## Rollout plan

Order designed so each step is independently rollback-able and the only
unavoidable wait is DNS propagation.

1. **App changes first.** Add `/healthz`, the gRPC `Health` service,
   and the `noAuth` allowlist entry. `just deploy staging`, sanity-check
   over Tailscale, then `just deploy prod`. **Do not flip
   `cookies_secure` yet.**
2. **Apply Route53 zones only.** First terraform apply creates
   `slowmonster.com.` and `slowmo.sh.` hosted zones. Note the four NS
   records each zone got assigned.
3. **Flip nameservers at Namecheap.** Set Custom DNS on each domain to
   the four Route53 nameservers from step 2. Verify with
   `dig +short NS slowmonster.com @8.8.8.8` until you see AWS NS
   records (typically 30 min to a few hours).
4. **Apply the rest of terraform.** ACM cert + DNS validation records +
   ALB + target groups + listener rules + listener + alb_sg + the new
   ingress rules on the host SG. Cert validates within a minute or two
   now that DNS is authoritative. ALB comes up; target groups poll the
   new health endpoints and turn healthy.
5. **Verify each hostname.**
   - `curl -v https://slowmonster.com/healthz` → `200 ok`, valid cert
   - `curl -v https://staging.slowmonster.com/healthz` → ditto
   - `grpcurl slowmo.sh:443 grpc.health.v1.Health/Check` → `SERVING`
   - `grpcurl staging.slowmo.sh:443 grpc.health.v1.Health/Check` → `SERVING`
   - Browser-load `https://slowmonster.com/login` to confirm the web
     UI renders.
   - `slowmo` CLI configured with `slowmo.sh:443` completes a request
     end-to-end.
6. **Flip `cookies_secure=true`.** Update `/opt/slowmonster/prod.env`
   and `staging.env` (or re-run the updated
   `setup-host-for-slowmonster` script), then
   `systemctl restart slowmonster@prod slowmonster@staging`. Verify
   login still works in a browser via HTTPS.
7. **Done.** Tailscale gRPC ingress rules stay as a fallback; drop them
   whenever you're comfortable.

### Rollback per step

- Steps 1–2: revert / `terraform destroy` of just the new resources.
  No external visibility yet.
- Step 3: revert NS at Namecheap. TTL-bound recovery (30 min default),
  which is why steps 4+ should wait for propagation rather than racing
  it.
- Step 4: `terraform destroy` of cert / ALB / target groups; zones and
  registration unaffected.
- Step 6: set `SLOWMOSRV_COOKIES_SECURE=false`, restart. Browsers
  re-accept cookies on the Tailscale-HTTP path.

## Cost

Steady-state monthly delta over the existing bill:

- ALB: ~$16/mo base + light LCU charges ≈ **$18–20/mo**.
- Two Route53 hosted zones: **$1/mo** total.
- ACM cert: free.
- Bandwidth and CloudWatch logs: negligible at slowmonster's scale.

Total: **~$20/mo** added.

## Decisions log

These are the brainstorming decisions that produced this design, kept
inline so the *why* survives:

- **Sequence vs passkey-auth: public exposure first; passkey-auth waits.**
  The passkey-auth branch's prod design references `slowmonster.com` as
  the WebAuthn RPID and as the device-code `/activate` host. Landing it
  in prod requires this work first. Rejected: bundling them
  (coordinated cutover); doing staging-only first.
- **Compute: stay on the existing host (formerly "bastion").** Smallest
  infra delta; deploy mechanism, secrets, log forwarding, systemd unit
  unchanged. Rejected: own EC2 (~+$15/mo, role separation but extra
  host to manage), Fargate (larger lift, new image build, NAT or VPC
  endpoints needed).
- **Routing: two domains, single ALB, host-header rules.**
  `slowmonster.com` for HTTP/web, `slowmo.sh` for gRPC. Rejected: single
  hostname with path-based routing (less clear), single hostname with
  content-type routing (works but less idiomatic), multiple ports on
  one hostname (corp networks block non-443).
- **DNS: registrar stays Namecheap; zones delegated to Route53.**
  Apex ALIAS for ALB, ACM auto-validation, terraform-managed records.
  Rejected: keeping DNS at Namecheap (apex CNAME emulation, manual
  cert-validation records).
- **Both prod and staging exposed publicly.** Cost is essentially zero
  (extra cert SANs, two extra ALB rules). Required for end-to-end
  passkey validation pre-prod. Rejected: prod-only (loses pre-prod
  validation path), prod now / staging later (just defers an additive
  change).
- **No WAF, no CloudFront, no end-to-end TLS in this work.** Cheapest
  path; all three are additive later.
- **TLS terminates at the ALB.** Standard AWS pattern; ACM auto-renewal;
  app already has a `cookies_secure` config flag so doesn't depend on
  observing TLS state directly.
- **Bastion → host rename split into Phase A (cheap) and Phase B
  (forced replacement, deferred).** AWS-side identifiers can keep
  saying "bastion" indefinitely without affecting anything.

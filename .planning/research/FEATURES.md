# Feature Research: Multi-Backend CLI Hardening

**Domain:** Multi-backend AI coding session manager (CodeLayer with Claude Code + Gemini CLI)
**Researched:** 2026-02-12
**Confidence:** HIGH

## Feature Landscape

### Table Stakes (Users Expect These)

Features users assume exist. Missing these = product feels incomplete.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| Health/availability reporting per backend | Users need to know why launch failed before attempting | LOW | Existing: `IsClaudeAvailable()`, `IsCLIAvailable()`. Extend health endpoint to report both backends |
| Clear error messages when backend unavailable | Industry standard: show what's missing + how to fix | LOW | Git fallback patterns, VS Code language server errors set expectation |
| Visual indicator of selected backend status | Real-time feedback prevents wasted draft creation effort | MEDIUM | Session table already has "G" badge. Add status icons (available/unavailable) to draft form |
| Backend version reporting | Troubleshooting requires version info; debugging tool incompatibilities | LOW | Claude: `GetClaudeVersion()` exists. Gemini: add `GetVersion()` wrapper |
| Graceful degradation when one backend down | If Claude fails, Gemini sessions should still work | LOW | Already implemented: clients initialized independently, draft validation skipped |
| Error recovery suggestions | Tell users where binary should be, how to install | MEDIUM | Docker Desktop, apt/dpkg recovery patterns: "Install with: npm install -g @google/generative-ai-cli" |

### Differentiators (Competitive Advantage)

Features that set the product apart. Not required, but valuable.

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| Auto-fallback on launch failure | If selected backend unavailable, offer to switch + retry | MEDIUM | Git SSH/HTTPS fallback pattern. Requires modal: "Claude not found. Try Gemini?" |
| Backend-specific configuration UI | Per-backend settings (custom binary paths, model defaults) | HIGH | Terraform provider pattern. Extend existing Claude path config to multi-backend |
| Health check dashboard | Unified status view: both backends, versions, paths, MCP setup | MEDIUM | Prometheus/Grafana pattern for multi-dependency status. Separate settings page |
| Proactive health monitoring | Poll backend availability, show notification when binary installed/removed | HIGH | VS Code language server pattern: watch PATH, notify on changes. Requires background polling |
| Backend compatibility warnings | "Gemini doesn't support proxy mode" before launch | MEDIUM | Prevents user confusion. Check config constraints per backend at draft creation |
| Session migration between backends | "Rerun this session with Gemini instead" | HIGH | Defer to v2+. Requires session history export/import, prompt extraction |

### Anti-Features (Commonly Requested, Often Problematic)

Features that seem good but create problems.

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| Automatic backend selection | "Just pick the best one for me" | Unpredictable behavior, user confusion about which CLI ran | Explicit selection with smart defaults (last used, or first available) |
| Real-time backend switching mid-session | "Switch from Claude to Gemini while running" | Incompatible session state formats, different tool capabilities | Finish session, offer to continue with different backend |
| Deep binary validation (feature detection) | "Check if backend supports all features before launch" | Expensive startup checks, false negatives, version-specific fragility | Fail fast on launch with clear error, let CLI report its own limitations |
| Unified abstraction over all backends | "Single API for all CLI tools" | Lowest-common-denominator features, hides backend-specific strengths | Expose backend differences, let users choose based on capabilities |

## Feature Dependencies

```
[Health Reporting]
    └──requires──> [Backend Version Detection]

[Visual Status Indicators]
    └──requires──> [Health Reporting]

[Auto-Fallback]
    └──requires──> [Health Reporting]
    └──requires──> [Error Recovery Suggestions]

[Backend Configuration UI]
    └──requires──> [Health Reporting]
    └──enhances──> [Error Recovery Suggestions]

[Proactive Monitoring]
    └──requires──> [Health Reporting]
    └──enhances──> [Visual Status Indicators]

[Backend Compatibility Warnings]
    └──requires──> [Backend-Specific Configuration]
```

### Dependency Notes

- **Health Reporting requires Version Detection:** Cannot report "healthy" without confirming binary executes and returns version
- **Auto-Fallback requires Error Recovery:** Fallback modal should include installation instructions for originally selected backend
- **Proactive Monitoring enhances Status Indicators:** Background polling keeps indicators current without manual refresh
- **Backend Configuration expands Health Reporting:** Custom binary paths need validation/health checks

## MVP Definition

### Launch With (v1.1 Hardening Milestone)

Minimum viable hardening — what's needed for production-ready multi-backend.

- [x] **Basic health reporting** — `IsCLIAvailable()` implemented, used in launch validation
- [ ] **Extended health endpoint** — Add Gemini to `/health` API response (currently Claude-only)
- [ ] **Frontend status indicators** — Show backend availability in draft form before user types
- [ ] **Error messages with recovery steps** — When launch fails, explain binary not found + installation command
- [ ] **Backend version reporting** — Expose Gemini version via API (Gemini client already has `GetVersion()`)
- [ ] **Integration tests for backend unavailability** — Test error paths, fallback scenarios

### Add After Validation (v1.2+)

Features to add once core multi-backend is stable.

- [ ] **Auto-fallback modal** — When launch fails, offer to switch backend with one click
- [ ] **Health check dashboard** — Dedicated settings page showing both backends, MCP status, paths
- [ ] **Backend-specific configuration** — UI for setting Gemini path, Claude path independently
- [ ] **Compatibility warnings** — Draft form shows "Proxy not supported" when Gemini + proxy enabled

### Future Consideration (v2+)

Features to defer until multi-backend patterns are proven.

- [ ] **Proactive health monitoring** — Background polling with notifications when binary availability changes
- [ ] **Session migration** — "Continue this session with different backend"
- [ ] **Advanced diagnostics** — Detailed health report (PATH contents, binary permissions, MCP connectivity)

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority | Notes |
|---------|------------|---------------------|----------|-------|
| Extended health endpoint | HIGH | LOW | P1 | Blocks error messaging, status indicators |
| Frontend status indicators | HIGH | MEDIUM | P1 | Prevents wasted effort on unavailable backend |
| Error messages with recovery | HIGH | LOW | P1 | Standard UX expectation, reduces support burden |
| Backend version reporting | MEDIUM | LOW | P1 | Required for troubleshooting, easy to add |
| Integration tests | HIGH | MEDIUM | P1 | Prevents regressions, validates error paths |
| Auto-fallback modal | MEDIUM | MEDIUM | P2 | Nice UX polish, not critical |
| Health check dashboard | MEDIUM | HIGH | P2 | Better as dedicated feature than inline |
| Backend configuration UI | MEDIUM | HIGH | P2 | Extend existing Claude path config pattern |
| Compatibility warnings | LOW | MEDIUM | P2 | Prevents confusion but not launch-blocking |
| Proactive monitoring | LOW | HIGH | P3 | Background polling adds complexity |
| Session migration | LOW | HIGH | P3 | Complex, unclear user demand |

**Priority key:**
- P1: Must have for v1.1 hardening milestone
- P2: Should have for v1.2+ polish
- P3: Nice to have, defer to v2+

## Implementation Patterns from Similar Tools

### Health Reporting Patterns

**Docker Desktop:** Displays backend status (Kubernetes, containerd) with visual indicators + version numbers. Health endpoint reports degraded state when optional components unavailable. ([Docker Desktop Release Notes](https://docs.docker.com/desktop/release-notes/))

**HCP Terraform:** Health assessments with per-dependency status. Shows error messages for each failed assertion. Pauses health checks after errored run. ([Health assessments in HCP Terraform](https://developer.hashicorp.com/terraform/cloud-docs/workspaces/health))

**VS Code Language Servers:** Show "unavailable" status in status bar when server fails to start. Display stderr output in output panel for debugging. ([VS Code Language Server Extension Guide](https://code.visualstudio.com/api/language-extensions/language-server-extension-guide))

**CodeLayer Current:** `/health` endpoint returns `degraded` when Claude unavailable, includes path/error in response. Good pattern to extend for Gemini. ([sessions.go:1500-1565](https://github.com/humanlayer/humanlayer))

### Error Handling UX Patterns

**Git Protocol Fallback:** When SSH fails, automatically retry with HTTPS. Suggest SSH key setup in error message. ([GitHub SSH Workaround](https://www.scivision.dev/github-status-ssh-workaround))

**Backend Error Best Practices 2026:** Send toast notifications for transient errors while resetting UI to previous state (non-blocking). Implement retry with exponential backoff for temporary unavailability. ([Error Handling from Backends to the Frontend](https://thenewstack.io/error-handling-from-backends-to-the-frontend/))

**CodeLayer Current:** Shows "directory not found" modal with option to create directory + retry launch. Good pattern for backend unavailability. ([DraftLauncherForm.tsx:710-714](https://github.com/humanlayer/humanlayer))

### Configuration Management Patterns

**asdf Version Manager:** Per-tool configuration with shared global config. Auto-detects binaries in common locations with fallback to PATH. ([asdf GitHub](https://github.com/asdf-vm/asdf))

**Kubectl Context Switching:** Shows current context in status, `kubectl config use-context` to switch. Tools like kubectx add fuzzy search + recent history. ([Kubectl Get Context Guide](https://spacelift.io/blog/kubectl-get-context))

**CodeLayer Current:** Runtime Claude path updates via `/config` endpoint. Validates path exists + is executable. Persists to config file. Good pattern to extend per-backend. ([sessions.go:1578-1607](https://github.com/humanlayer/humanlayer))

## Competitor Feature Analysis

| Feature | Docker Desktop | VS Code | CodeLayer (Current) | Our v1.1 Target |
|---------|----------------|---------|---------------------|-----------------|
| Multi-backend status | ✅ Visual indicators for K8s, containerd | ✅ Language server status in status bar | ⚠️ Claude-only health endpoint | ✅ Extend to both backends |
| Version reporting | ✅ Shows component versions | ✅ Shows extension + server versions | ✅ Claude version in /health | ✅ Add Gemini version |
| Error recovery | ✅ "Reset Kubernetes" button | ✅ "Reload Window" action | ⚠️ Generic toast errors | ✅ Contextual fix suggestions |
| Path configuration | ✅ Settings for backend paths | ✅ Extension settings per tool | ✅ Claude path via /config | 🔄 Extend to Gemini path |
| Proactive monitoring | ✅ Poll backend status | ❌ Manual refresh | ❌ Check on launch only | 🔄 Defer to v1.2+ |
| Auto-fallback | ❌ Manual backend selection | ❌ Manual extension install | ❌ Manual backend selection | 🔄 Add modal in v1.2 |

**Legend:**
- ✅ Implemented
- ⚠️ Partial/limited
- ❌ Not present
- 🔄 Planned

## Testing Strategy

### Unit Tests (Go)

- `session/manager_test.go`: Test `IsCLIAvailable()` for both backends, version reporting, error messages
- `geminicli/client_test.go`: Test version parsing, path detection, error cases

### Integration Tests (Go)

**Scenario: Claude unavailable, Gemini available**
- Health endpoint returns `degraded` with Claude error, Gemini OK
- Launch with `cli_backend: "claude"` fails with clear error
- Launch with `cli_backend: "gemini"` succeeds

**Scenario: Both backends unavailable**
- Health endpoint returns `degraded` with both errors
- Launch attempt fails with "no backends available" error

**Scenario: Binary path configuration**
- Update Claude path → health check reflects new path
- Update Gemini path → health check reflects new path
- Invalid path → error message with recovery steps

### Frontend Tests (TypeScript)

- `DraftLauncherForm.test.tsx`: Backend selector shows status indicators
- `Layout.test.tsx`: Health check polling updates status
- Error toast content includes installation commands

### Manual Testing Checklist

1. **Health Reporting**
   - [ ] Open CodeLayer with both binaries installed → both show available
   - [ ] Rename `claude` binary → health shows Claude unavailable, Gemini OK
   - [ ] Rename `gemini` binary → health shows both unavailable
   - [ ] `/health` API returns correct status for each scenario

2. **Error Messages**
   - [ ] Select Claude, launch → clear error if Claude missing
   - [ ] Error includes installation command for missing binary
   - [ ] Select Gemini, launch → clear error if Gemini missing

3. **Visual Indicators**
   - [ ] Draft form shows backend availability before typing
   - [ ] Status updates when binary installed/uninstalled (requires refresh)
   - [ ] Session table "G" badge visible for Gemini sessions

4. **Version Reporting**
   - [ ] Settings/health page shows versions for both binaries
   - [ ] Version mismatch warnings (if applicable)

5. **Configuration**
   - [ ] Set custom Claude path → validates, updates health
   - [ ] Set custom Gemini path → validates, updates health
   - [ ] Invalid path → shows error, keeps previous value

## Sources

### Health Check Patterns
- [Docker Desktop Release Notes](https://docs.docker.com/desktop/release-notes/) - Backend status indicators
- [HCP Terraform Health Assessments](https://developer.hashicorp.com/terraform/cloud-docs/workspaces/health) - Dependency health reporting
- [VS Code Language Server Guide](https://code.visualstudio.com/api/language-extensions/language-server-extension-guide) - Server unavailability UX
- [API Health Check Patterns](https://microservices.io/patterns/observability/health-check-api.html) - Liveness vs readiness checks
- [Complete Health Checks](https://medium.com/@tbobm/complete-health-checks-and-why-they-matter-8b2120d86e4f) - Dependency verification

### Error Handling UX
- [Error Handling Backends to Frontend](https://thenewstack.io/error-handling-from-backends-to-the-frontend/) - Toast notifications, retry patterns
- [GitHub SSH Workaround](https://www.scivision.dev/github-status-ssh-workaround) - Protocol fallback patterns
- [Error Message UX](https://www.pencilandpaper.io/articles/ux-pattern-analysis-error-feedback) - User-friendly error design
- [Backend Error Handling Best Practices](https://medium.com/@afolayanolatomiwa/error-handling-in-backend-applications-best-practices-and-techniques-1e4cd94c2fa5) - Recovery mechanisms

### Configuration Management
- [asdf Version Manager](https://github.com/asdf-vm/asdf) - Multi-tool binary detection
- [Kubectl Context Switching](https://spacelift.io/blog/kubectl-get-context) - Backend selection UX
- [kubectx Guide](https://medium.com/@amareswer/kubectx-guide-easy-kubernetes-context-switching-f586030ff5df) - Fast context switching patterns

### Testing Strategies
- [API Testing Checklist 2026](https://testsigma.com/blog/api-testing-checklist/) - Health check testing
- [Docker Health Check Best Practices](https://oneuptime.com/blog/post/2026-01-30-docker-health-check-best-practices/view) - Validation approaches

---
*Feature research for: Multi-Backend CLI Hardening*
*Researched: 2026-02-12*
*Confidence: HIGH - Based on existing codebase analysis + verified industry patterns*

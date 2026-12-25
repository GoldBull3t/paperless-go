# Release Acceptance Criteria (Production Readiness Gate) — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)  
**Current Score:** **1 / 10 fully validated** (must reach **10 / 10** before storing highly confidential production documents)

- [ ] **1.** Zero open CRITICAL or HIGH vulnerabilities after independent re-audit (`MASTER-01`..`04` currently open).
- [ ] **2.** Automated authorization tests covering all document access paths (list, get, preview, download, thumb, bulk, merge, search, semantic search, share links, vault, scanner).
- [ ] **3.** Real backup-and-restore drill completed on a clean container with verified DB integrity and decrypted document checksums.
- [ ] **4.** Database & file integrity tests verified — including atomic two-phase vault key rotation (`MASTER-02`).
- [ ] **5.** Core user flows covered by automated Go + Playwright E2E tests (no silent HTTP 200 errors on failed PDF ops).
- [ ] **6.** Zero known CRITICAL or HIGH functional bugs (`MASTER-02`, `MASTER-04`, `MASTER-05` currently open).
- [ ] **7.** Failure-injection & crash-recovery tests for background task queue (`internal/queue`), SQLite busy contention, and interrupted consumption.
- [ ] **8.** Accessibility (`axe-core` WCAG 2.2 AA) and responsive viewport validation (`1440×900`, `768×1024`, `390×844`) completed in a live browser.
- [ ] **9.** Verified logs and backups do not leak secrets, credentials, or confidential document contents (fix `MASTER-06`, `MASTER-07`, `MASTER-14`).
- [x] **10.** Automated CI builds with `go vet`, `CGO_ENABLED=1 go test -race`, Docker SBOM, and provenance (`.github/workflows/docker.yml`) — *still add `govulncheck`, `gosec`, `gitleaks`, `trivy` and documented rollback procedure*.

## Change Management Rules
1. Small, isolated commits per finding ID.
2. Every fix includes a regression test failing before the fix and passing after.
3. Never weaken assertions, auth checks, or encryption controls to pass tests.
4. Run `go vet ./...`, `go test -race -count=1 ./...`, and `git status` (no stray `.secret_key` files) before merging.

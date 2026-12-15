# WHAT:       Mutation proofs for the refresh-rotation tests added 2026-12-14 (commits b4c0ef6, f067a96).
# WHY:        The independent AC pass (AC-refresh-rotation.md) found MUST criteria covered only by deleted
#             throwaway tests. New committed tests were added; each must FAIL when its defect is reinstated.
# SUPERSEDES: nothing.  SUPERSEDED-BY: nothing -- current.
# EVIDENCE:   scripts/mutate.sh runs below, each with the comment-only negative control (registry G20).

| # | Defect reinstated in pkg/oauth/token/token.go | Test that must fail | Result |
|---|---|---|---|
| M1 | revoke the old token BEFORE storing the new one (AC-20) | TestRefreshStoreFailureKeepsOldToken | FIRED (control EQUIVALENT), exit 0 |
| M2 | stored row drops scope (AC-8) | TestRefreshChainCarriesIdentityScopeAndRefusesReplay | FIRED (control EQUIVALENT), exit 0 |
| M3 | response scope taken from the request (`scope=admin`) (AC-8) | TestRefreshChainCarriesIdentityScopeAndRefusesReplay | FIRED (control EQUIVALENT), exit 0 |
| M4 | client-ownership check disabled (AC-15) | TestRefreshWrongClientDoesNotBurnOwnersToken | FIRED (control EQUIVALENT), exit 0 |
| M5 | the ORIGINAL production bug: revoke the NEW refresh token (regression) | TestRefreshChainCarriesIdentityScopeAndRefusesReplay | FIRED (control EQUIVALENT), exit 0 |
| M6 | revoked-token check disabled, so replay succeeds (AC-13/28) | TestRefreshChainCarriesIdentityScopeAndRefusesReplay | FIRED (control EQUIVALENT), exit 0 |
| M7 | new access token born expired (`ExpiresAt: time.Now()`) -- verifier loop 3 O2, previously INERT (AC-5) | TestRefreshChainCarriesIdentityScopeAndRefusesReplay (TokenManager check) | FIRED (control EQUIVALENT), exit 0 |

Not covered here (pre-existing, follow-up ACT:refresh-rotation-hardening): concurrent replay race (AC-26),
reuse detection, cookie refresh path, revoke-failure handling, Postgres-only test run, and the AC file's
RFC section numbers (written from memory; the RFC sites were blocked).

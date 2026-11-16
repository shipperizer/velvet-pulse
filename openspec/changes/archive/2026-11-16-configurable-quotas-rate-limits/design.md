# Design

## Context

See `proposal.md`. Rate limits currently come from env vars. Plan quotas are hardcoded.

## Goals / Non-Goals

**Goals:**
- Make rate limits and plan quotas configurable.
- Preserve defaults for backward compatibility.

**Non-Goals:**
- Dynamic per-project overrides.

## Decisions

### 1. Config Fields
- **Decision**: Add `UserRateLimit`, `ProjectRateLimit`, and `PlanQuotas` to `Config`.
- **Rationale**: Keeps configuration in one place.

### 2. Plan Quota Lookup
- **Decision**: Pass configured quotas into `CreateSandboxWithinQuota` via repository constructor or method parameter.
- **Rationale**: Avoids global state.

## Risks / Trade-offs

- **[Risk] Missing config defaults** -> **Mitigation**: Keep current defaults.

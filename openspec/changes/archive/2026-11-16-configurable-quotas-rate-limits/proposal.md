# Proposal

## Why

Plan sandbox quotas are hardcoded and rate limits come only from environment variables. Operators cannot tune limits without rebuilding or redeploying.

## What Changes

- Add configurable rate-limit values through config and environment variables.
- Add configurable plan quota values through config and environment variables.
- Update `CreateSandboxWithinQuota` to use configured plan limits instead of hardcoded values.

## Capabilities

### New Capabilities
- None

### Modified Capabilities
- `rate-limiting`: Rate limits become configurable.
- `sandbox-lifecycle`: Plan quotas become configurable.

## Impact

- **Code**: `internal/config`, `internal/domain`, `internal/storage/postgres`.
- **Config**: New environment variables for plan quotas.

# Changelog

## [0.2.2](https://github.com/shipperizer/velvet-pulse/compare/v0.2.1...v0.2.2) (2026-11-19)


### Bug Fixes

* **ci:** add actions:read permission for scorecard SARIF upload ([4f0cb9b](https://github.com/shipperizer/velvet-pulse/commit/4f0cb9b276e78645ee73741c5c7c157d87b5357f))
* **ci:** grant contents:read permission to scorecard analysis job ([bcffec2](https://github.com/shipperizer/velvet-pulse/commit/bcffec2d50af48cac9f5277fe70125332a6c6822))
* **ci:** make SARIF code-scanning upload non-fatal and publish Scorecard summary ([318584c](https://github.com/shipperizer/velvet-pulse/commit/318584c65752e0688452854912c4b428138d631e))
* **ci:** pass PAT_TOKEN repo_token to scorecard-action for private repo ([0148c34](https://github.com/shipperizer/velvet-pulse/commit/0148c34e135e54e2d2b1734a77e9ab990829101c))

## [0.2.1](https://github.com/shipperizer/velvet-pulse/compare/v0.2.0...v0.2.1) (2026-11-18)


### Bug Fixes

* **test:** account for sliding-window decay across minute boundary in 10k rate-limit test ([644b79a](https://github.com/shipperizer/velvet-pulse/commit/644b79ae65577d417c770dfb24a83cc0099590d7))

## [0.2.0](https://github.com/shipperizer/velvet-pulse/compare/v0.1.0...v0.2.0) (2026-11-18)


### Features

* add domain models and PostgreSQL storage layer ([76cf229](https://github.com/shipperizer/velvet-pulse/commit/76cf22949a17422f420a4eb5fee1c8d8fcb4c06f))
* add environment configuration loading ([baec79a](https://github.com/shipperizer/velvet-pulse/commit/baec79a6423d0599a2d6f7640d2c222afcede9c5))
* add lazy user provisioning and project membership middleware ([bfbbcbf](https://github.com/shipperizer/velvet-pulse/commit/bfbbcbf13c5181708edd74d83a0a17f927eb18fb))
* add PostgreSQL configuration and sqlc setup ([729ba8a](https://github.com/shipperizer/velvet-pulse/commit/729ba8aadcec15644e9938422ba256222a399eb0))
* add project and sandbox HTTP endpoints ([9bdc144](https://github.com/shipperizer/velvet-pulse/commit/9bdc1447dca20a840c7a07e46f7f046ac9e4af2b))
* add Redis sliding-window rate limiter ([cf9c019](https://github.com/shipperizer/velvet-pulse/commit/cf9c0190d6f54b2e3b22aeea3522706f5c59a366))
* add RS256 JWKS bearer authentication middleware ([f5178d8](https://github.com/shipperizer/velvet-pulse/commit/f5178d815bd88fccffd268f2a8a582c6108ac829))
* add service observability endpoints ([8e6f2b1](https://github.com/shipperizer/velvet-pulse/commit/8e6f2b1c24e9f2b73b4adf8ca310cf1c8a116f60))
* **api:** add /version endpoint and CI/release workflows ([b798e5c](https://github.com/shipperizer/velvet-pulse/commit/b798e5c3066f9d00a9c0aa9d65abe31d31988328))
* **api:** add plan upgrade endpoints and wire dynamic limits ([0b59a1f](https://github.com/shipperizer/velvet-pulse/commit/0b59a1fff9f68a02d8d1b486b4a5c655002a0fc2))
* **cli:** add plan management subcommands ([dd6bf79](https://github.com/shipperizer/velvet-pulse/commit/dd6bf792877716eb39057cfa46b8d04e6d06b8de))
* **cli:** add user management CLI and fix .gitignore ([1c73def](https://github.com/shipperizer/velvet-pulse/commit/1c73def66f856cccc3ef34608fcbee064ce46b8f))
* **config:** make rate limits and plan quotas configurable ([3780cbc](https://github.com/shipperizer/velvet-pulse/commit/3780cbc10789039fb1024469c04c9509952da4b5))
* **config:** parse environment configuration via envconfig and add LOG_LEVEL ([f80110e](https://github.com/shipperizer/velvet-pulse/commit/f80110e437dfb6c0c0929560e967582334ee00e6))
* implement OAuth2 state store and login/callback handlers ([dc278f4](https://github.com/shipperizer/velvet-pulse/commit/dc278f49d7c971fcbc6c66859acc42c1dd1278d4))
* **logging:** configure zap JSON logger level from LOG_LEVEL ([bba3137](https://github.com/shipperizer/velvet-pulse/commit/bba313764837e2113dfe7713fb794f78b36d331f))
* **migrate:** add standalone cmd/migrate and remove startup auto-migration ([d2ea824](https://github.com/shipperizer/velvet-pulse/commit/d2ea824054e80d8dd8fbc44f66b0f401c67b5212))
* **observability:** add zap structured logging and HTTP duration histogram ([4d3f64c](https://github.com/shipperizer/velvet-pulse/commit/4d3f64c3a3a167f03b2d9eff0ef4e07de984125a))
* **pagination:** add keyset pagination to projects and limit+1 lookahead ([5dfba04](https://github.com/shipperizer/velvet-pulse/commit/5dfba043f457ba16cc369bd3ac26c94fef406609))
* **ratelimit:** add plan cache and dynamic per-project rate limits ([d90f308](https://github.com/shipperizer/velvet-pulse/commit/d90f3083154c88d374bc8aaebc9bf57b190dae01))
* **storage:** add plans schema migration and sqlc queries ([d2be1db](https://github.com/shipperizer/velvet-pulse/commit/d2be1db819fbfe91f595a42dfb67df79f9c89ff4))
* wire server routes and graceful shutdown ([a08ea06](https://github.com/shipperizer/velvet-pulse/commit/a08ea069fd2bb139055eb27d8f8fd7a826c31f38))


### Bug Fixes

* **http:** bound unmatched Prometheus route labels and enforce 1 MB request body limit ([cb6110a](https://github.com/shipperizer/velvet-pulse/commit/cb6110a378f30fc8899237af184a8feab0c2f44a))
* **scripts:** pass --ignore-stdin to httpie calls for non-interactive CI ([8d947cd](https://github.com/shipperizer/velvet-pulse/commit/8d947cd99a89dc3cea2e269c0a794d2c567d14f7))
* **skaffold:** support local registry push, emptyDir postgres, and script port-forward ([8cb2c6d](https://github.com/shipperizer/velvet-pulse/commit/8cb2c6de5ecdb7c2907f38e114c8ba4c0db5ba8d))
* **storage:** track schema_migrations with advisory lock, read-first user upsert, and UUIDv7 sandboxes ([4cb619b](https://github.com/shipperizer/velvet-pulse/commit/4cb619bfb65f8b8e213c91051a382f7bfa23e3dc))


### Performance Improvements

* **auth:** cache JWT sub to user_id mapping in Redis ([4fe7b25](https://github.com/shipperizer/velvet-pulse/commit/4fe7b251ec954bd71e24abd34e0b256e0377a96a))

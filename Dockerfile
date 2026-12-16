# syntax=docker/dockerfile:1

FROM debian:bookworm-slim AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        bash binutils coreutils diffutils grep gzip util-linux \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY scripts/dev/bootstrap.sh scripts/dev/selfhost.sh scripts/dev/
COPY scripts/tools/wasi_run_module.mjs scripts/tools/
COPY tetra-compiler/ tetra-compiler/
COPY lib/core/ lib/core/
COPY lib/experimental/ lib/experimental/
COPY lib/sys/ lib/sys/
COPY runtime/selfhost/*.tetra runtime/selfhost/
COPY cli/internal/cmd/scaffold/templates/ cli/internal/cmd/scaffold/templates/
COPY cli/internal/cmd/smoke.list cli/internal/cmd/
COPY compiler/codegen/backend/wasm32_web/*.js compiler/codegen/backend/wasm32_web/
COPY compiler/codegen/cpuraster/runtime.h compiler/codegen/cpuraster/
COPY compiler/driver/feature_catalog.json compiler/driver/
COPY compiler/frontend/formats/catalog.json compiler/frontend/formats/
COPY compiler/frontend/module/interpolation.t4 compiler/frontend/module/
COPY packages/tetra-surface/lib/ packages/tetra-surface/lib/
COPY packages/tetra-surface/objects/*.o packages/tetra-surface/objects/
COPY packages/tetra-surface/web/*.js packages/tetra-surface/web/*.wasm packages/tetra-surface/web/
COPY packages/tetra-ui/lib/ packages/tetra-ui/lib/
COPY testdata/selfhost/recursive.t4 testdata/selfhost/
COPY examples/cli/smoke/basic/tooling_tests.tetra examples/cli/smoke/basic/
RUN --network=none bash scripts/dev/bootstrap.sh

FROM debian:bookworm-slim

ARG TETRA_VERSION=v1.0.0

LABEL org.opencontainers.image.title="Tetra Language"
LABEL org.opencontainers.image.description="Tetra Language CLI and compiler"
LABEL org.opencontainers.image.source="https://github.com/BoSuY0/Tetra_Language"
LABEL org.opencontainers.image.version="${TETRA_VERSION}"
LABEL org.opencontainers.image.licenses="Apache-2.0"

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /src/tetra /usr/local/bin/tetra
COPY --from=build /src/t /usr/local/bin/t
RUN --network=none cmp /usr/local/bin/tetra /usr/local/bin/t && t doctor \
    && test "$(tetra version)" = "$TETRA_VERSION"

WORKDIR /work
CMD ["tetra", "version"]

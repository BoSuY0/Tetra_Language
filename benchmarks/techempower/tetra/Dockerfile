FROM golang:1.26.5-bookworm AS build

WORKDIR /src
RUN apt-get update \
  && apt-get install -y --no-install-recommends libssl-dev \
  && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum go.work go.work.sum ./
COPY cli ./cli
COPY compiler ./compiler
COPY internal ./internal
COPY lib ./lib
COPY tools ./tools
COPY scripts/dev/bootstrap.sh ./scripts/dev/bootstrap.sh
COPY benchmarks/techempower/tetra/native ./benchmarks/techempower/tetra/native
RUN bash scripts/dev/bootstrap.sh \
  && mkdir /out \
  && ./tetra build -target linux-x64 -release -linker cc -l ssl -l crypto \
    -o /out/tetra-techempower benchmarks/techempower/tetra/native/server.tetra

FROM debian:bookworm-slim

RUN apt-get update \
  && apt-get install -y --no-install-recommends curl ca-certificates libssl3 tini \
  && rm -rf /var/lib/apt/lists/*
RUN useradd --system --home /nonexistent --shell /usr/sbin/nologin tetra
COPY --from=build /out/tetra-techempower /usr/local/bin/tetra-techempower

ENV TETRA_TE_HOST=0.0.0.0
ENV TETRA_TE_PORT=8080
ENV TETRA_TE_PG_HOST=tfb-database
ENV TETRA_TE_PG_PORT=5432
ENV TETRA_TE_PG_USER=benchmarkdbuser
ENV TETRA_TE_PG_DATABASE=hello_world

EXPOSE 8080
HEALTHCHECK --interval=2s --timeout=2s --retries=30 \
  CMD curl -fsS http://127.0.0.1:8080/db >/dev/null || exit 1
USER tetra
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/tetra-techempower"]

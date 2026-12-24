FROM node:20-bookworm-slim AS web

COPY ./ui/html /workdir

RUN cd /workdir/ && npm ci --no-audit --no-fund && npm run build

FROM golang:1.25-bookworm AS build

RUN apt-get update && apt-get install -y --no-install-recommends build-essential git ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY . /go/src/github.com/mrhaoxx/OpenNG
COPY --from=web /workdir/dist /go/src/github.com/mrhaoxx/OpenNG/ui/html/dist

RUN cd /go/src/github.com/mrhaoxx/OpenNG && ./build.sh -o /NetGATE

FROM debian:bookworm-slim AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

COPY --from=build /NetGATE /NetGATE

ENTRYPOINT ["/NetGATE"]

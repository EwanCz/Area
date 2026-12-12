# One image for the three back-end binaries (ADR 0001); each container starts one of them.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

# Atlas Community, built from its source at a release tag: the official download
# links only offer "latest", which is not reproducible. The commit is checked
# too, so a moved tag fails the build. Bump both together (docs/technology/persistence.md).
FROM golang:1.26-alpine AS atlas
ARG ATLAS_VERSION=v1.4.0
ARG ATLAS_COMMIT=e933d0b70620e67e8e0972e47f2c03a1dc38d333
# git only clones Atlas, whose commit is checked below; a pinned apk version
# breaks the build as soon as Alpine drops it.
# hadolint ignore=DL3018
RUN apk add --no-cache git
RUN git clone --quiet --depth 1 --branch "${ATLAS_VERSION}" https://github.com/ariga/atlas.git /src \
    && test "$(git -C /src rev-parse HEAD)" = "${ATLAS_COMMIT}"
WORKDIR /src/cmd/atlas
RUN CGO_ENABLED=0 go build -trimpath -o /out/atlas .

# Applies the migrations once, then exits; Compose starts the back end after it
# (build target "migrate"). A failed migration exits non-zero.
FROM alpine:3.22 AS migrate
COPY --from=atlas /out/atlas /usr/local/bin/atlas
COPY migrations /migrations
# The folder also holds the Go package that embeds atlas.sum; Atlas needs only the SQL.
RUN rm -f /migrations/*.go
# nobody, by its uid: Kubernetes' runAsNonRoot can only check a numeric user.
USER 65534
ENTRYPOINT ["sh", "-c", "exec atlas migrate apply --dir file:///migrations --url \"$DATABASE_URL\""]

# Keep this stage last: it is the one built when no target is given.
FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
# nobody, by its uid (see the migrate stage).
USER 65534
CMD ["api"]

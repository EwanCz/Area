# One image for the three back-end binaries (ADR 0001); each container starts one of them.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
USER nobody
CMD ["api"]

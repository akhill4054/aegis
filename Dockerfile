FROM --platform=$BUILDPLATFORM golang:1.26.12 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/server/ ./cmd/server/
COPY internal/ ./internal/
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
ENV HOST=0.0.0.0 PORT=8080 GIN_MODE=release
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/server"]

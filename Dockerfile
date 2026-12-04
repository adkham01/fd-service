# syntax=docker/dockerfile:1

# ---- Build ----
FROM public.ecr.aws/docker/library/golang:1.26-alpine AS build
WORKDIR /src

# Download the dependencies first, so that this layer is reused until go.mod or go.sum change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# The templates, static files and migrations are embedded, so the result is one static binary.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goals-hub ./cmd/goals-hub

# ---- Run ----
# Distroless has no shell and no package manager: only the binary, CA certificates and a
# non-root user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/goals-hub /usr/local/bin/goals-hub

EXPOSE 8080
USER 65532:65532

# The binary checks itself, because the image has no curl.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/usr/local/bin/goals-hub", "healthcheck"]

# The command can be replaced: `migrate` applies the database migrations and exits.
ENTRYPOINT ["/usr/local/bin/goals-hub"]
CMD ["serve"]

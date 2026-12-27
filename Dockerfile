# The container image of the Armrest server. See deploy/README.md.
#
#   docker build -t armrest .
#
# Go builds for the target platform on the platform of the build, so a
# multi-platform build needs no emulation. The web app is plain files that
# the Go binary embeds: there is no web build.

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY VERSION ./
COPY cmd/ cmd/
COPY internal/ internal/
RUN --mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
	-ldflags="-s -w -X main.version=$(cat VERSION)" -o /out/armrest ./cmd/armrest \
	&& mkdir /out/state

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/armrest /armrest
COPY --from=build --chown=65532:65532 /out/state /state
WORKDIR /
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/armrest", "-state", "/state"]
CMD ["-config", "/config/setup.yaml"]

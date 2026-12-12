FROM --platform=$BUILDPLATFORM golang:1-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -ldflags "-s -w -X main.version=${VERSION}" -o /beacon .

FROM gcr.io/distroless/static:nonroot
COPY --from=build /beacon /beacon
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/beacon"]

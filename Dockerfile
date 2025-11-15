    FROM golang:1.24 AS build

    ARG TARGETOS
    ARG TARGETARCH
    
    ENV CGO_ENABLED=0 \
        GOOS=${TARGETOS} \
        GOARCH=${TARGETARCH} 
    
    WORKDIR /app
    
    COPY go.mod go.sum ./
    RUN --mount=type=cache,target=/go/pkg/mod go mod download
    
    COPY . .

    RUN --mount=type=cache,target=/root/.cache/go-build \
        --mount=type=cache,target=/go/pkg/mod \
        make build

    
    FROM alpine:3.22
    
    WORKDIR /app
    COPY --from=build /app/bin/mcp-nutanix .
    
    ENTRYPOINT ["/app/mcp-nutanix"]
    
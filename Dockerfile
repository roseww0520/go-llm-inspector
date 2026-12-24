FROM golang:1.25-alpine AS mock-build
WORKDIR /src
COPY go.mod ./
COPY cmd/mock cmd/mock
COPY internal/mock internal/mock
RUN CGO_ENABLED=0 go build -trimpath -o /mock ./cmd/mock

FROM alpine:3.22 AS mock
COPY --from=mock-build /mock /mock
USER 65532:65532
ENV MOCK_CONTAINER=1
EXPOSE 9090
ENTRYPOINT ["/mock"]

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
ARG GOPROXY=https://proxy.golang.org,direct
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY migrations migrations
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/server ./cmd/admin ./cmd/migrate

FROM golang:1.25-alpine AS race
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY --from=build /go/pkg/mod /go/pkg/mod
COPY --from=build /src /src
RUN --network=none CGO_ENABLED=1 GOPROXY=off go test -count=1 -race ./...
RUN --network=none CGO_ENABLED=1 GOPROXY=off go test -race -count=10 -v ./internal/task/...

FROM alpine:3.22
COPY --from=build /out/ /
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]

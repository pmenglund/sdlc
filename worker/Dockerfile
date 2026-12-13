FROM scratch
COPY go /go
COPY sdlc-worker /sdlc-worker
ENV PATH=/go/bin GOROOT=/go GOCACHE=/tmp/cache HOME=/tmp GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
USER 65532:65532
ENTRYPOINT ["/sdlc-worker"]

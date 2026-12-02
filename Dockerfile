FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /taskflow ./cmd/api && mkdir /data && chown 65532:65532 /data
FROM scratch
COPY --from=build /taskflow /taskflow
COPY --from=build /src/web /web
COPY --from=build /src/docs /docs
COPY --from=build --chown=65532:65532 /data /data
VOLUME ["/data"]
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/taskflow"]

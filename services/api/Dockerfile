FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /monitor .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S monitor && adduser -S -G monitor monitor && mkdir /data && chown monitor:monitor /data
COPY --from=build /monitor /usr/local/bin/monitor
USER monitor
ENV MONITOR_ADDR=0.0.0.0:8080 MONITOR_STORE=/data/endpoints.json
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1
ENTRYPOINT ["/usr/local/bin/monitor"]

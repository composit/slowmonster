FROM golang:1.16-alpine as serverbuild
WORKDIR /go/src/server
COPY . .
# Static build required so that we can safely copy the binary over.
RUN CGO_ENABLED=0 go install -ldflags '-extldflags "-static"'

FROM alpine:3.13 as certsandzones
RUN apk --no-cache add tzdata zip ca-certificates
WORKDIR /usr/share/zoneinfo
# -0 means no compression.  Needed because go's
# tz loader doesn't handle compressed data.
RUN zip -q -r -0 /zoneinfo.zip .

FROM scratch
# the test program:
COPY --from=serverbuild /go/bin/server /server
# the timezone data:
ENV ZONEINFO /zoneinfo.zip
COPY --from=certsandzones /zoneinfo.zip /
# the tls certificates:
COPY --from=certsandzones /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
ENTRYPOINT ["/server"]

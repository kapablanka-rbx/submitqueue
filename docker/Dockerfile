FROM golang:1.23-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -o /out/submitqueue ./cmd/submitqueue
RUN CGO_ENABLED=0 go build -o /out/sqctl ./cmd/sqctl

FROM alpine:3.20

RUN apk add --no-cache ca-certificates && \
    adduser -D -u 1000 squser

COPY --from=builder /out/submitqueue /usr/local/bin/submitqueue
COPY --from=builder /out/sqctl /usr/local/bin/sqctl

USER squser
EXPOSE 8080

ENTRYPOINT ["submitqueue"]

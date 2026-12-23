FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go schema.sql ./
COPY cmd/wechat-reprint ./cmd/wechat-reprint
RUN CGO_ENABLED=0 go build -o /api . && CGO_ENABLED=0 go build -o /wechat-reprint ./cmd/wechat-reprint
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
COPY --from=build /api /api
COPY --from=build /wechat-reprint /wechat-reprint
ENV REPRINT_WORKER=1
USER 65534
ENTRYPOINT ["/api"]

# Stage 1: ビルドステージ (Goプログラムのコンパイル)
FROM golang:1.22-alpine AS builder

RUN apk update && apk add --no-cache ffmpeg

WORKDIR /app

COPY go.mod ./
RUN go mod download

COPY main.go .

RUN CGO_ENABLED=0 go build -a -installsuffix netgo -ldflags "-s -w" -o /go-transcoder main.go

# ---

# Stage 2: 実行ステージ
FROM alpine:latest

# FFmpegをインストール (実行に必要)
RUN apk update && apk add --no-cache ffmpeg

WORKDIR /app

COPY --from=builder /go-transcoder /usr/local/bin/go-transcoder

RUN mkdir -p /app/input
RUN mkdir -p /app/output

ENTRYPOINT ["/usr/local/bin/go-transcoder"]
CMD ["/app/input", "/app/output"]
# 1. Fixed Stage Name to lowercase
FROM public.ecr.aws/docker/library/golang:1.24.2-alpine AS build

RUN go install github.com/pressly/goose/v3/cmd/goose@latest
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
# Added CGO_ENABLED=0 for compatibility with alpine
RUN CGO_ENABLED=0 go build -o main .

# ---------------------------------------------------------
FROM alpine:latest

# 2. Fixed Case and Version (v0.6.1 is the latest stable jwilder release)
ENV DOCKERIZE_VERSION=v0.6.1

# 3. Fixed the wget URL and added extraction logic (.tar.gz)
RUN apk update --no-cache \
    && apk add --no-cache wget openssl \
    && wget https://github.com/jwilder/dockerize/releases/download/$DOCKERIZE_VERSION/dockerize-alpine-linux-amd64-$DOCKERIZE_VERSION.tar.gz \
    && tar -C /usr/local/bin -xzvf dockerize-alpine-linux-amd64-$DOCKERIZE_VERSION.tar.gz \
    && rm dockerize-alpine-linux-amd64-$DOCKERIZE_VERSION.tar.gz \
    && apk del wget

WORKDIR /app

# 4. Fixed --from matching and path typos (usr not user)
COPY --from=build /app/main .
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY app/migrations ./app/migrations
COPY static ./static
COPY templates ./templates

EXPOSE 8080

CMD ["./main"]
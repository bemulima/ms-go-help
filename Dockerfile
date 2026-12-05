FROM golang:1.24.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ms-go-help ./cmd/ms-go-help && CGO_ENABLED=0 go build -o /out/ms-go-help-cli ./cmd/ms-go-help-cli && CGO_ENABLED=0 go build -o /out/ms-go-help-migrate ./cmd/ms-go-help-migrate
FROM alpine:3.21
RUN apk add --no-cache ca-certificates && addgroup -S help && adduser -S -G help help
COPY --from=build /out/ /usr/local/bin/
USER help
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/ms-go-help"]

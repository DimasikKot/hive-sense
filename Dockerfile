FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY config/ ./config/
COPY docs/swagger/ ./docs/swagger/
USER 65534:65534

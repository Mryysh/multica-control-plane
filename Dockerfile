FROM node:24-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/cmd/controlplane/web ./cmd/controlplane/web
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/controlplane ./cmd/controlplane

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 -H controlplane
COPY --from=build /out/controlplane /controlplane
EXPOSE 8091
USER controlplane
ENTRYPOINT ["/controlplane"]

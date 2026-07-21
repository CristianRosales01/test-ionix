FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
# build binary as /app/task-service so name is clear
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/task-service ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
	&& addgroup -S app \
	&& adduser -S app -G app
WORKDIR /app
# copy binary and set ownership/permissions for the non-root user
COPY --from=build --chown=app:app /app/task-service /app/task-service
RUN chmod +x /app/task-service
USER app
EXPOSE 8080
ENTRYPOINT ["/app/task-service"]

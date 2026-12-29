FROM golang:1.27.5-alpine AS build
WORKDIR /client
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -o /bin/client .

FROM alpine:3.25
COPY --from=build /bin/client /usr/local/bin/client
ENTRYPOINT ["sleep", "infinity"]

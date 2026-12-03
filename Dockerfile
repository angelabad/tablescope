# syntax=docker/dockerfile:1
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tablescope .

FROM scratch
COPY --from=build /tablescope /tablescope
USER 65532:65532

EXPOSE 8080

ENTRYPOINT ["/tablescope"]
CMD ["-csv", "/data/data.csv"]

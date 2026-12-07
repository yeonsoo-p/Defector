# syntax=docker/dockerfile:1

FROM node:22-alpine AS web-builder
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml* ./
RUN if [ -f pnpm-lock.yaml ]; then pnpm install --frozen-lockfile; else npm install; fi
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS go-builder
ARG DEFECTOR_VERSION=dev
ARG DEFECTOR_COMMIT=local
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . ./
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -tags embedui -trimpath \
    -ldflags="-s -w -buildid= -X main.version=${DEFECTOR_VERSION} -X main.commit=${DEFECTOR_COMMIT}" \
    -o /out/defector ./cmd/defector

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go-builder /out/defector /defector
USER 65532:65532
EXPOSE 8080 8081 9090
HEALTHCHECK --interval=15s --timeout=5s --retries=3 CMD ["/defector", "healthcheck"]
ENTRYPOINT ["/defector"]
CMD ["serve"]

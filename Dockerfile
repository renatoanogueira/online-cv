# Imagens fixadas pelo digest do índice (amd64 e arm64).
FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS compilacao
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd ./cmd
COPY internal ./internal
COPY templates ./templates
RUN CGO_ENABLED=0 go build -trimpath -o /cv ./cmd/cv

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
# Pacotes de uma data fixa do snapshot.debian.org: mesma versão do Chromium e
# das fontes em qualquer máquina. Para atualizar, mude a data.
ARG SNAPSHOT=20261215T000000Z
RUN printf 'deb [check-valid-until=no] http://snapshot.debian.org/archive/%s/%s %s main\n' \
      debian "$SNAPSHOT" trixie \
      debian "$SNAPSHOT" trixie-updates \
      debian-security "$SNAPSHOT" trixie-security \
      > /etc/apt/sources.list \
 && rm -f /etc/apt/sources.list.d/debian.sources \
 && apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates chromium fonts-dejavu-core fonts-liberation poppler-utils \
 && rm -rf /var/lib/apt/lists/*
COPY --from=compilacao /cv /usr/local/bin/cv
# o usuário do contêiner não tem pasta própria, e o Chromium precisa de uma
ENV HOME=/tmp
USER 65534:65534
WORKDIR /trabalho
ENTRYPOINT ["cv"]

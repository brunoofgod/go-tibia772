# syntax=docker/dockerfile:1
# O gameserver num container só (specs/07-runtime.md, 5.7): o binário
# estático e o mundo sintético. O mundo real do operador entra só por
# volume (/game no compose, montado pelo `gameserver init`); a imagem não leva dado nenhum do original.
FROM golang:1.23 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY test/fixtures/world /out/data
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gameserver ./cmd/gameserver \
 && mkdir -p /out/data/save /out/data/log /out/data/bin /out/game

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build --chown=65532:65532 /out/data /data
# vazio: o volume do mundo real (compose) herda o dono
COPY --from=build --chown=65532:65532 /out/game /game
COPY --from=build /out/gameserver /gameserver
VOLUME /data
EXPOSE 7171 7172
# o jogo escuta em todas as interfaces; o IP anunciado é o do mundo
ENTRYPOINT ["/gameserver", "-world", "/data", "-bind", "0.0.0.0", "-clean-pid"]

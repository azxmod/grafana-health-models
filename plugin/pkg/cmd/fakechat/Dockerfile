# The fake chat channel (main.go, pkg/engine/channels/teams/teamsfake): standard library only. Built by docker-compose with
# plugin/ as the context (Dockerfile.dockerignore keeps it to the files below).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY pkg/engine/channels/teams pkg/engine/channels/teams
COPY pkg/engine/channels/slack/slackfake pkg/engine/channels/slack/slackfake
COPY pkg/engine/directory/graphfake pkg/engine/directory/graphfake
COPY pkg/cmd/fakechat pkg/cmd/fakechat
RUN CGO_ENABLED=0 go build -o /fakechat ./pkg/cmd/fakechat

FROM scratch
COPY --from=build /fakechat /fakechat
USER 65534
EXPOSE 9199
ENTRYPOINT ["/fakechat"]

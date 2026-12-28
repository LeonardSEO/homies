# Local Linux test. From the repo root:
#   docker build -t homies-test test && docker run --rm --init -v "$PWD:/src:ro" homies-test
FROM golang:1.27-trixie
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends \
    zsh fish git openssh-client openssh-server python3 dbus gnome-keyring libsecret-tools procps \
    && useradd -m -s /bin/bash tester && mkdir -p /run/sshd
USER tester
ENV CI=1 GOTOOLCHAIN=local
WORKDIR /src
CMD ["sh", "-c", "go vet ./... && go test -v ./..."]

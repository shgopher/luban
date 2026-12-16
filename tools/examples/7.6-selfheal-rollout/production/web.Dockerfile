FROM scratch
ARG VERSION=unknown
ENV VERSION=$VERSION
COPY server /server
ENTRYPOINT ["/server"]

FROM scratch
ARG TARGETARCH
COPY --chmod=0555 dist/atomix-linux-${TARGETARCH} /atomix
COPY skills/ais-atomix /skills/ais-atomix
USER 65532:65532
ENTRYPOINT ["/atomix"]

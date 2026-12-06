FROM scratch
ARG TARGETARCH
COPY --chmod=0555 dist/atomix-linux-${TARGETARCH} /atomix
USER 65532:65532
ENTRYPOINT ["/atomix"]

# ourfruit container images

Build either image from the repository root:

```sh
docker build -t ourfruit .
docker build -f Dockerfile.rootless -t ourfruit:rootless .
```

Both images store persistent files under `/var/lib/ourfruit`. The rootless image
also needs a persistent mount for `/etc/ourfruit`. Its process runs as UID 1000
and needs write access to both directories. For an existing volume, see the
[migration notes](../docs/build-source.md#existing-installations).

# Deploy

Armrest runs on minerva, the home server, as a Docker stack ([[design-questions#Q5]]). The stack belongs in the homelab repo; this file says what it needs. The issue is [[deploy-on-minerva]].

## The container

- Image: `ghcr.io/worldofzero/armrest:<version>`, which `.github/workflows/image.yml` builds on each push to `main`, from the `Dockerfile`.
- `/config/setup.yaml`: the setup file (a bind mount, read only). Start from `examples/media-room.yaml`.
- `/state`: tokens and certificates (a bind mount, owned by 65532): the Roon token, and the pairing certificate of the Shield.
- `ARMREST_HASS_TOKEN`: a long-lived Home Assistant token of a user with only the rights Armrest needs. The name comes from `hass.token_env` in the setup file.

## The network

- The server must reach the Roon Core on its macvlan address. A container on the normal Docker networks of minerva cannot reach a macvlan address of the same host. So the container joins the macvlan network of the Roon stack with its own LAN address and a fixed MAC, as the Roon search provider and Music Assistant do.
- The LAN address is also the address of the remote for phones on the LAN, and of the local DNS record for its MagicDNS name ([[design-questions#Q13]]).
- HTTPS: with `-https :443`, the server gets the certificate of its MagicDNS name from the Tailscale sidecar, over the socket that `-tailscaled` names ([[0001-certificate-from-the-sidecar]]). The sidecar shares the socket in a volume, and sets `TS_PERMIT_CERT_UID` to 65532. Serve of the sidecar must be off, because it takes port 443. The plain `-listen` port then serves `/healthz` and sends the rest to HTTPS.
- Without `-https`, the server serves plain HTTP. A phone runs the app, but without the service worker, so it does not open from the cache.

## Find the entities

The `entities` command lists the media players, remotes, and scenes of Home Assistant, with the sources of each media player:

```sh
docker exec app-armrest /armrest entities -url https://homeassistant.example.ts.net
```

## Pair the Shield

The Shield shows a code on its screen. Run the pairing in the container once:

```sh
docker exec -it app-armrest /armrest pair -config /config/setup.yaml -state /state shield
```

## Approve Roon

On the first start, open Roon, Settings, Extensions, and select **Enable** for **Armrest**.

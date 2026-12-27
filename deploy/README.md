# Deploy

Armrest runs on minerva, the home server, as a Docker stack ([[design-questions#Q5]]). The stack belongs in the homelab repo; this file says what it needs. The issue is [[deploy-on-minerva]].

## The container

- Image: built from the `Dockerfile` in this repo.
- `/config/setup.yaml`: the setup file (a bind mount, read only). Start from `examples/media-room.yaml`.
- `/state`: tokens and certificates (a bind mount, owned by 65532): the Roon token, and the pairing certificate of the Shield.
- `ARMREST_HASS_TOKEN`: a long-lived Home Assistant token of a user with only the rights Armrest needs. The name comes from `hass.token_env` in the setup file.

## The network

- The server must reach the Roon Core on its macvlan address. A container on the normal Docker networks of minerva cannot reach a macvlan address of the same host. So the container joins the macvlan network of the Roon stack with its own LAN address and a fixed MAC, as the Roon search provider and Music Assistant do.
- The LAN address is also the address of the remote for phones on the LAN, and of the local DNS record for its MagicDNS name ([[design-questions#Q13]]).
- HTTPS with the Tailscale certificate (tsnet) is not built yet: [[tsnet-certificate]]. Until then, the server serves plain HTTP. A phone runs the app, but without the service worker, so it does not open from the cache.

## Pair the Shield

The Shield shows a code on its screen. Run the pairing in the container once:

```sh
docker exec -it armrest /armrest pair -config /config/setup.yaml -state /state shield
```

## Approve Roon

On the first start, open Roon, Settings, Extensions, and select **Enable** for **Armrest**.

# HTTPS (optional)

kaketus works over plain HTTP, and that's the default: friends scan the code and
play straight away. Some browser features, however, only work in a *secure
context*:

| Feature                                | HTTP                         | HTTPS |
| -------------------------------------- | ---------------------------- | ----- |
| Controller, rumble, fullscreen button  | ✅ (Android, desktop)         | ✅     |
| Install to home screen (PWA)           | ❌                            | ✅     |
| Keep screen awake while playing        | ❌                            | ✅     |
| Fullscreen on iPhone (via home screen) | ❌                            | ✅     |

If you play often with the same people, HTTPS is worth setting up once.

## Getting a certificate the phones trust

A certificate is only useful if the phones trust it. Two practical ways:

### 1. A real domain name (smoothest for guests)

If you own a domain, point a name such as `games.example.com` at your computer's
**LAN** IP (an `A` record to `192.168.x.y` works fine). Then get a certificate
with an ACME client that supports the DNS-01 challenge, such as
[lego](https://go-acme.github.io/lego/), [acme.sh](https://github.com/acmesh-official/acme.sh)
or certbot with a DNS plugin. Your computer doesn't need to be reachable from
the internet. Every phone trusts the certificate without any setup.

```sh
KAKETUS_TLS_CERT=/path/to/fullchain.pem
KAKETUS_TLS_KEY=/path/to/privkey.pem
KAKETUS_PUBLIC_URL=https://games.example.com:8080
```

### 2. A local CA (for your own devices)

[mkcert](https://github.com/FiloSottile/mkcert) creates a local certificate
authority:

```sh
mkcert -install
mkcert 192.168.1.10 my-laptop.local
```

Each phone must then install and trust the mkcert root CA (`mkcert -CAROOT`
shows where it is). That's fine for your own phones, but too much friction for
guests.

## Notes

- To use port 443, either grant the binary the capability
  (`sudo setcap cap_net_bind_service=+ep kaketus`) or keep a high port in the URL.
- A self-signed certificate that phones don't trust is worse than plain HTTP:
  browsers show a full-page warning, and service workers still refuse to install.

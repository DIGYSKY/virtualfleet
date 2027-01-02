# The API

The web interface and the command line go through the same API: everything that they do, a program can do. Its contract is [`api/openapi.yaml`](../../api/openapi.yaml) (OpenAPI 3). It describes each address, its fields and its errors; an editor such as [Swagger Editor](https://editor.swagger.io/) shows it as pages.

## First call

Create a token, with the weakest role that is enough. It is shown only once:

```sh
sudo vfctl add token script role=viewer
```

```sh
curl --cacert virtualfleet.crt -H "Authorization: Bearer $VF_TOKEN" https://192.168.1.10:7443/api/v1/instances
```

`virtualfleet.crt` is a copy of `/var/lib/virtualfleet/tls.crt`. With a [domain and a recognized certificate](installation.md#open-the-interface-elsewhere), `--cacert` is no longer needed. On the node, `root` and the group `virtualfleet` need no token:

```sh
sudo curl --unix-socket /run/virtualfleet/virtualfleet.sock http://virtualfleet/api/v1/instances
```

## What to know

- The addresses begin with `/api/v1`. A field may be added to an answer; none goes away or changes its meaning in version 1.
- A change gives an **operation**, which goes on after the answer: read it until its final state.
- An error has a stable `code`, made for programs, and a `message` in English.
- A token manages neither accounts nor tokens ([ADR-0019](../adr/0019-un-jeton-n-admet-personne.md)).
- The token of an AI agent gets `approval_required` for what waits for a person to accept: see [AI agents](agents.md).
- For a script, `vfctl … --output json` gives the same data as the API.
- For JavaScript, Python, Rust, Java and PHP, an [SDK](sdk.md) saves you from writing the requests.

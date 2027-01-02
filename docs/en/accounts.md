# Accounts, roles and access

| Role | What it allows |
| --- | --- |
| `viewer` | See everything, except the audit, the accounts and the tokens. No console |
| `operator` | Also: start, stop, open a console (except in a container that has access to the node), deploy an app (a commit of the branch or a tag that it follows), run the scripts of a VM again, run a routine, take an instance out of an entrypoint for a while, hide an alert |
| `admin` | Everything |

An administrator invites with a link, valid once and for 24 hours (`vfctl add account`). `vfctl invite` makes another one: it is also the answer to a forgotten password or a lost phone. Turn on two-factor authentication in "My account". A password has at least 12 characters, and more than common words or keys that follow each other. A session ends after 12 hours, or after 2 hours without an open page. Five failed connections block the address for 15 minutes.

An API token never has more rights than the account that created it, and goes away with it. It lasts 90 days, unless `expires=` says otherwise. It manages neither accounts nor tokens: that takes an account, `admin.token` or the socket of the node ([ADR-0019](../adr/0019-un-jeton-n-admet-personne.md)). `vfctl audit` keeps for a year what was done, asked or refused, with its author and origin ([ADR-0018](../adr/0018-comptes-et-audit.md)).

```sh
sudo vfctl add account dora role=operator   # gives an invitation link
sudo vfctl add token ci role=viewer         # an access for a program; for an AI agent, see below
sudo vfctl passwd dora                      # change your own password; also: totp on, totp off
sudo vfctl operations                       # what VirtualFleet did, or is doing now
sudo vfctl audit --result refused           # who tried what
```

A token made for an AI agent (`agent=yes`) has other limits: see [AI agents](agents.md).

## The remote command line

On the node, `vfctl` goes through `/run/virtualfleet/virtualfleet.sock`, without a password, for `root` and the group `virtualfleet`. From another machine, it reads `~/.config/virtualfleet/config.toml` (with `chmod 600`):

```toml
server = "https://192.168.1.10:7443"
token = "vf_…"        # given by "vfctl add token"
fingerprint = "…"         # the one that "vfctl setup" prints
```

The variable `VIRTUALFLEET_TOKEN` takes the place of the token of this file. On the node, it also replaces every right that the socket gives with those of the token.

With the package, bash, zsh and fish complete the commands with the Tab key.

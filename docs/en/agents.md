# AI agents

An AI agent, such as Claude Code, can use VirtualFleet: read the state of the server and the logs, restart an instance, deploy an app. What creates, changes or deletes waits for your approval.

## What an agent does

| The agent wants to | What happens |
| --- | --- |
| Read | Done at once |
| Start, stop, restart, take an instance out of the traffic for a while, cancel a deployment or a routine | Done at once, except with `ask-to-operate=yes` |
| Deploy, go back to a version, start a preview | Done at once, except with `ask-to-deploy=yes` |
| Create, change, delete, back up, restore, run a routine | Waits for an administrator to accept |
| Accounts, tokens, audit, secrets, saved accesses, console, firewall, settings, updates | Refused, even with an approval |

The role of its token remains a ceiling:

- `viewer`: it reads, and nothing else.
- `operator`: it reads, starts, stops and deploys. It cannot ask for anything more.
- `admin`: it can also ask for the rest.

This limit belongs to the token. It is the same when the agent goes through `vfctl` or the API.

## Create its token

In the interface: Settings, "API tokens", then tick "For an AI agent". Or on the node:

```sh
sudo vfctl add token claude agent=yes role=admin
sudo vfctl add token claude-careful agent=yes role=admin ask-to-deploy=yes ask-to-operate=yes   # also asks before it deploys and stops
```

These two options are checkboxes in the interface. The agent knows which ones apply to it: `vfctl whoami` gives them too. They are chosen when the token is created.

One token for each agent: the audit then says which one did what, and you can revoke a single one.

## Connect the agent

### At the address of the interface

The interface needs [a domain and a recognized certificate](installation.md#open-the-interface-elsewhere): the agents refuse the certificate that VirtualFleet makes for itself, unless you give them [a copy](#with-the-certificate-of-virtualfleet). For Claude Code:

```sh
claude mcp add --transport http virtualfleet https://fleet.example.org/mcp --header "Authorization: Bearer vf_…"
```

For another agent, give the same address and the same header.

### With the certificate of VirtualFleet

Without a domain, on your local network or through an SSH tunnel, the agent has to know the certificate of the server. Copy it to your computer: it is not a secret.

```sh
ssh root@192.168.1.10 cat /var/lib/virtualfleet/tls.crt > ~/virtualfleet.crt
```

Claude Code reads it from the variable `NODE_EXTRA_CA_CERTS`, to give in `~/.claude/settings.json`, with the whole path:

```json
{ "env": { "NODE_EXTRA_CA_CERTS": "/Users/you/virtualfleet.crt" } }
```

Then add the server as above, at an address that the certificate knows: `localhost` through a tunnel, or the local address that the server had when it was installed. The other agents written in Node.js read the same variable. Do not use `NODE_TLS_REJECT_UNAUTHORIZED=0`: the agent would then give its token to any server.

### Through SSH, without a domain

`vfctl mcp` talks to the agent on the standard input and output. On the server, create an account that only serves for this, with an SSH key that only runs this command:

```sh
sudo useradd --create-home --groups virtualfleet agent
sudo install -d -o agent -g agent -m 700 /home/agent/.ssh
sudo vfctl add token claude agent=yes role=admin | sudo install -o agent -m 600 /dev/stdin /home/agent/token
echo 'command="vfctl mcp --token-file /home/agent/token",restrict ssh-ed25519 AAAA…' | sudo tee /home/agent/.ssh/authorized_keys
```

Then, on your computer, with this key:

```sh
claude mcp add virtualfleet -- ssh -i ~/.ssh/virtualfleet-agent agent@192.168.1.10
```

**Do not give an agent a terminal on the server** with `root`, `sudo`, the group `virtualfleet` or the group `docker`: it would have every right, and nothing on this page would hold it back.

## Answer a request

When an agent asks, an alert opens and goes to your [notifications](monitoring.md). The page "Agent requests", under Monitoring, shows what the server plans and the exact request. On the node:

```sh
sudo vfctl requests                           # those that wait
sudo vfctl requests k3m9x2ab                  # all that one of them holds
sudo vfctl accept k3m9x2ab
sudo vfctl refuse k3m9x2ab --reason "not before tonight"
```

- Accepting does what was asked, once. The agent has nothing to do again.
- A request expires after 24 hours.
- If things changed since, nothing is done: the agent has to ask again.
- Only an administrator answers, never a token.

Read the exact request before you accept: a command, a script or an image that the agent chose will run on your server.

## The secrets

An agent reads neither the secrets, nor the passwords, nor the values of the variables: it sees `(hidden)`. The secrets that VirtualFleet knows are also hidden in the logs. Some limits remain:

- A secret that a program writes in another form, such as base64, is not recognized. Nor is a secret of less than 6 characters.
- An agent that can push code to the repository of an app can put a program there that writes its secrets. Use `ask-to-deploy=yes` in this case.
- What an agent reads goes to the provider of its model, logs included.

## What the agent has to know

The [guide for agents](../agent-guide.md) is made to be given as it is to an agent that goes through `vfctl` or the API: commands, answers in JSON, exit codes and errors. With the MCP protocol, it does not need it: VirtualFleet explains everything when it connects.

## Know what it did

```sh
sudo vfctl audit --actor claude               # its actions, its requests and what it was refused
sudo vfctl delete token claude                # take its access away at once, and drop its requests
```

The audit also gives, for each action that was accepted, the ID of the request and who accepted it. The reasons for these choices: [ADR-0069](../adr/0069-agents-ia.md) and [ADR-0071](../adr/0071-accord-d-une-personne.md) (in French).

# VirtualFleet for Python

Client of the API of [VirtualFleet](https://virtualfleet.fr), which manages Docker containers and KVM virtual machines.

```sh
pip install virtualfleet-sdk
```

Python 3.11 or newer, with the types. No dependency. The module is `virtualfleet`.

```python
import os
from virtualfleet import Client

fleet = Client("https://fleet.example.org:7443", os.environ["VF_TOKEN"], ca="virtualfleet.crt")
items = fleet.list_instances()["items"]
fleet.wait(fleet.restart_instance("web"))
for line in fleet.follow_logs("web"):
    print(line["text"])
```

The token is made in VirtualFleet, in the settings. `virtualfleet.crt` is the copy of the certificate of the server; with a recognized certificate, leave `ca` out.

The number of a version is the one of the VirtualFleet it was made for. [Documentation](https://github.com/DIGYSKY/virtualfleet/blob/main/docs/en/sdk.md), [issues](https://github.com/DIGYSKY/virtualfleet/issues). Licence: MIT.

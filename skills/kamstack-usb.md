---
name: kamstack-usb
description: Choose or re-pick the MeshCore radio and write its by-id path into kam.yml.
---

# When to use

After first connecting a radio, after replugging it into a different port, or
when KAM cannot open the serial device.

# Command

```sh
sudo kamstack usb
```

# What it does

Lists the serial devices and their by-id paths, picks the MeshCore-compatible
radio, and writes `/dev/serial/by-id/...` into `/etc/kamstack/kam.yml`.

# Follow-up

Restart the pair if KAM does not reload the config on its own:

```sh
sudo kamstack restart
```

Never hand-edit `kam.yml` to use `/dev/ttyUSB*`; the kernel renumbers those.

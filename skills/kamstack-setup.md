---
name: kamstack-setup
description: Prepare a fresh KAM + KAMmon node on a Raspberry Pi with kamstack setup.
---

# When to use

On a fresh Pi, after installing `kamstack` and before plugging in the radio.
Also when reconfiguring a node whose `/etc/kamstack/` does not exist yet.

# Command

```sh
sudo kamstack setup
```

Options: `--node-name N` (default: the host name), `--port P` (default
`/dev/ttyUSB0`, replace it later with `kamstack usb`) and `--yes` to accept
defaults without asking.

# What it does

- Creates the `kamstack` user, `/opt/kamstack/bin`, `/etc/kamstack` and
  `/var/lib/kamstack`.
- Writes `kam.yml` and `kammon.yml` with Pi-targeted defaults.
- Generates the KAMmon `admin` and `viewer` passwords and prints them **once**.
- Writes and enables the `kamstack-kam` and `kamstack-kammon` units, then starts
  them.

# Follow-up

Write the passwords down. Plug in the radio and run
[`kamstack usb`](kamstack-usb.md), then [`kamstack doctor`](kamstack-doctor.md).
`kamstack setup` refuses to run when either config already exists; edit or move
the files first.

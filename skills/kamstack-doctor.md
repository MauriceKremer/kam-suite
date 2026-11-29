---
name: kamstack-doctor
description: Produce a bug-report health report for a KAM/KAMmon node.
---

# When to use

When a node misbehaves, after an update, or before opening an issue.

# Command

```sh
sudo kamstack doctor
```

# Expected result

A readable report of:

- `kamstack` version and the paths it uses;
- the state of `kam.yml` and `kammon.yml`;
- the serial device and the modem link;
- both systemd units;
- KAM's API and KAMmon's HTTP status;
- free disk space;
- the last 20 journal lines;
- notes about known traps (an old database, a unit that cannot write its config
  directory).

# Follow-up

Attach the output to the issue. Do not delete `kam.db` to make a problem go
away; restore a backup instead.

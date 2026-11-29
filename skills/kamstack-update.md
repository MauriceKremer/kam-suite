---
name: kamstack-update
description: Check for and apply a matched KAM + KAMmon update with rollback.
---

# When to use

After a new `kam-suite` release is published, or on a schedule if the operator
has asked for one.

# Command

```sh
sudo kamstack update --check   # installed -> available; exit 0 current, 2 outdated
sudo kamstack update           # download, verify, back up, swap, health check
```

# What it does

`update` downloads the release manifest and both archives, verifies every
SHA-256, stops both units, backs up `kam.db`, its WAL files and `rooms/`, keeps
the newest three backups, swaps the binaries (the old ones stay as `kam.prev`
and `kammon.prev`), starts the pair and checks KAM's `/v1/status` and KAMmon's
`/` for 10 seconds.

# Expected result

```text
kam      0.8.7        -> 0.9.0
kammon   0.8.7        -> 0.9.0
```

and, after applying, the new versions plus the backup path.

# Follow-up

If the health check fails, `kamstack` puts the `.prev` binaries back and starts
the old version. For a manual rollback see
[kamstack-rollback.md](kamstack-rollback.md). An update never touches
`/etc/kamstack/*` or the database contents.

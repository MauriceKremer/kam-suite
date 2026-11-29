---
name: kamstack-logs
description: Read the systemd journal for the KAM and KAMmon units.
---

# When to use

When a service fails, restarts, or reports a problem in
[`kamstack status`](kamstack-status.md) or a manual change.

# Command

```sh
sudo kamstack logs          # last 100 lines from both units
sudo kamstack logs -n 500   # more history
sudo kamstack logs -f       # follow new lines; Ctrl-C to stop
```

# Expected result

The combined `journalctl` output for `kamstack-kam` and `kamstack-kammon`.

# Follow-up

`kamstack` never stores or rotates logs; `journalctl` owns them. Include the
relevant lines in a bug report. A KAM error mentioning `no such column` usually
means the database is from an older version: do not delete `kam.db`, restore a
backup instead.

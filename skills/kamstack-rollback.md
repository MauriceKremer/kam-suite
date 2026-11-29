---
name: kamstack-rollback
description: Return a node to the previous kam and kammon binaries after an update.
---

# When to use

After a successful update that you want to undo, or when investigating a
problem and you have decided the previous release behaved better.

`kamstack update` already rolls back automatically when its health check fails.
This skill is for a deliberate manual rollback.

# Command

```sh
sudo systemctl stop kamstack-kam kamstack-kammon
sudo mv /opt/kamstack/bin/kam.prev /opt/kamstack/bin/kam
sudo mv /opt/kamstack/bin/kammon.prev /opt/kamstack/bin/kammon
sudo systemctl start kamstack-kam kamstack-kammon
```

# Expected result

Both units start with the previous versions. Check with
[`kamstack status`](kamstack-status.md) and `kamstack version`.

# Follow-up

An update also leaves a database backup in `/var/lib/kamstack/backups/`. Restore
it only if the new version changed the database and the old binary cannot read
it; do not delete `kam.db`.

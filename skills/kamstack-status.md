---
name: kamstack-status
description: Show what the KAM and KAMmon services are doing on a node.
---

# When to use

First check when a node is not answering, after a reboot, or before an update.

# Command

```sh
sudo kamstack status
```

# Expected result

One screen:

- the `systemctl is-active` state of `kamstack-kam` and `kamstack-kammon`;
- the HTTP status of KAM's `/v1/status` and KAMmon's `/`;
- the modem link reported by KAM (or `unknown`).

# Follow-up

`active` for both units and `200` for both endpoints means the pair is running.
If a unit is failed, read the journal with
[`kamstack logs`](kamstack-logs.md). If HTTP is unreachable but the unit is
active, run [`kamstack doctor`](kamstack-doctor.md).

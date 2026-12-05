# Pinned KAM contract

[FeatureKamApi.md](FeatureKamApi.md) is an identical copy of
[kam/docs/FeatureKamApi.md](../../kam/docs/FeatureKamApi.md). KAM owns it. The
monorepo tag versions this copy together with KAM, so there is no separate
commit pin file.

Links inside the copy are written relative to KAM's own `kam/docs/`
directory, because the copy is byte-identical to the source. From
`docs/kam-api/` those paths do not resolve; follow the source in `kam/docs/` or
open the file in the repository. The transport rules behind the one listener are
in [kam/docs/FeatureUnifiedApi.md](../../kam/docs/FeatureUnifiedApi.md), the API's
decisions in [kam/docs/DECISIONS.md](../../kam/docs/DECISIONS.md), and the shipped
endpoints in [kam/docs/APIdetails.md](../../kam/docs/APIdetails.md).

## Check for drift

```sh
diff kam/docs/FeatureKamApi.md docs/kam-api/FeatureKamApi.md
```

CI runs the same check.

## Update

1. Change the contract in the KAM module first.
2. Copy the file here and read the diff.
3. Update `kammon/internal/kam` types and `kammon/testdata/kam/*.json`, then run
   the tests. The fixtures decode with unknown fields rejected, so a new field in
   the contract fails the tests until the types know it.

## Fixtures

`kammon/testdata/kam/*.json` are example responses written by hand from the
contract. Replace them with recorded responses from a real node when you can
capture its traffic.

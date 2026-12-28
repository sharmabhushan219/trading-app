# Install Trading Gate v0.68 overlay

From the existing `v060` project root, copy/extract the overlay so that `README_V0.68.md`, `VERSION`, `docs/` and `scripts/` land in the project root.

The overlay is additive. It intentionally contains no Go application source, migration, dependency file, `.env`, database file, checkpoint or dataset. It does not overwrite your application implementation.

Then run:

```bash
bash scripts/verify-v068.sh
```

The verification log is created under `output/release/` with owner-only permissions. Follow `docs/V068_FINAL_ACCEPTANCE.md` for the remaining local checks and `docs/V068_MILESTONE_LEDGER.md` to avoid repeating completed work.

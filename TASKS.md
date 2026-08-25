# TASKS — fix xg merge flags + FlexUintIDs

> Branch: `fix/xg-merge-flags-flex-uint-ids`
> Follow-up do PR #11

## Checklist

- [x] `xg pr merge <n> --flags` aceita número antes das flags (`reorderFlagArgs`)
- [x] `FlexUintIDs` tolera JSON escalar vs array (evita 500 em list/view MR)
- [ ] PR + land + deploy + reinstalar `xg`

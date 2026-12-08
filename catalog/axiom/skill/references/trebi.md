---
description: The monitor events of the Axiom connection, their data, and how the connection polls the monitor history.
---

# Trebi events

Trebi starts the connector (`axiom-cli serve`). Do not start it yourself. It polls the history of each monitor at the interval "Check every" (`AXIOM_EVERY`, default and minimum `1m`). The room is the monitor: its id, with the monitor name as the room name.

- `state.changed`: a monitor triggered (history state `open`). A MatchEvent monitor gives one for each match.
- `state.recovered`: a monitor resolved (history state `closed`).

`data` has `key` (`state`), `old` (the state of the previous event, or null), `new` (`open` or `closed`), `monitor_id`, `monitor`, `type`, `datasets`, `query`, `check_id`, and `at` (the time of the check). The event id comes from the monitor, the time, and the state, so one history entry gives one event.

The first poll of a monitor sends no event: it records the time. Then each poll sends the new history entries, oldest first. After a stop, the next poll sends the entries of the stop, at most 7 days back. The state folder holds `axiom-monitors.json` (the cursor of each monitor, format 1).

To read more about a trigger, run the monitor query for the time of `at`:

```bash
axiom-cli query apl --start '<at - range>' --end '<at>' '<query>'
```

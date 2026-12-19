# feature_store.md — offline/online feature contract

- offline/online features must share one event-time definition.
- label_time is the as-of boundary for training rows; serving_time is when a request arrives.
- A feature value is visible only if its event_time <= the boundary.
- Offline training joins at label_time; online serving reads the latest value at serving_time.
- Never backfill a feature with data produced after label_time.
- Every feature has one owner, one event_time column, and one freshness SLA.
- Feature definitions live in code review; dashboard edits are not a source of truth.
- When a definition changes, bump the version and replay the offline/online parity check.
- Delete the feature if its event_time cannot be trusted.
- Owners review this contract once per quarter.
# Point-in-time feature join

Churn features for training must be joined as of label_time, not serving_time.
A point-in-time feature lookup returns the latest value whose event_time <= label_time.
If a point-in-time feature join uses the latest snapshot, future labels leak in.
Common bug: a point-in-time feature is computed after the label window and looks great offline.
Fix: make the offline point-in-time feature definition identical to the online lookup.
Tests: assert every offline point-in-time feature row has event_time <= label_time.
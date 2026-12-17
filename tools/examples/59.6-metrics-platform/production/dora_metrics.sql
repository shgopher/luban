CREATE TABLE dora_metrics (
  day DATE,
  deploys INT,
  lead_time_hours DOUBLE PRECISION
);

INSERT INTO dora_metrics VALUES
  ('2026-11-09', 3, 18.5),
  ('2026-11-10', 5, 12.0),
  ('2026-11-11', 2, 30.2),
  ('2026-11-12', 6, 9.8),
  ('2026-11-13', 4, 22.1),
  ('2026-11-14', 1, 41.0),
  ('2026-11-15', 5, 14.6);
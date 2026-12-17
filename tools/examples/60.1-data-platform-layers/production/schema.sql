-- 控制面元数据库：数据集清单 + 依赖关系（生产用 PostgreSQL 16）
CREATE TABLE datasets (
  name            text PRIMARY KEY,
  layer           text NOT NULL CHECK (layer IN ('ODS', 'DWD', 'DWS', 'ADS', 'APP')),
  owner           text NOT NULL DEFAULT '',
  sla_minutes     int  NOT NULL DEFAULT 0,
  classification  text NOT NULL DEFAULT '',
  retention_days  int  NOT NULL DEFAULT 0,
  exception_ticket text NOT NULL DEFAULT '',
  exception_until  date
);

CREATE TABLE pipelines (
  name           text PRIMARY KEY,
  owner          text NOT NULL DEFAULT '',
  output_dataset text NOT NULL REFERENCES datasets(name)
);

CREATE TABLE pipeline_inputs (
  pipeline text NOT NULL REFERENCES pipelines(name) ON DELETE CASCADE,
  dataset  text NOT NULL REFERENCES datasets(name),
  PRIMARY KEY (pipeline, dataset)
);
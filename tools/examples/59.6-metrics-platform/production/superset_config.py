import os

# 演示用配置：密钥和数据库连接都可以由环境变量覆盖
SECRET_KEY = os.environ.get("SUPERSET_SECRET_KEY", "luban596-demo-secret")
SQLALCHEMY_DATABASE_URI = os.environ.get(
    "SUPERSET_DATABASE_URI",
    "postgresql+psycopg2://superset:superset@luban596-pg:5432/superset",
)
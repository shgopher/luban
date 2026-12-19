FROM python:3.11-slim
ENV PIP_ROOT_USER_ACTION=ignore PYTHONUNBUFFERED=1
RUN pip install --no-cache-dir \
    mlflow-skinny==3.18.2 \
    scikit-learn==1.5.2 \
    pandas==2.2.3 \
    skops==0.12.0
WORKDIR /app

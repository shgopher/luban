FROM python:3.11-slim

RUN pip install --no-cache-dir \
    --index-url https://download.pytorch.org/whl/cpu \
    torch==2.15.0+cpu

WORKDIR /work
COPY train.py compare.py /work/

CMD ["python", "train.py", "--help"]
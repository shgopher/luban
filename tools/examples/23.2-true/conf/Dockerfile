FROM docker.m.daocloud.io/library/ubuntu:24.04
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq chrony iproute2 >/dev/null && rm -rf /var/lib/apt/lists/*
CMD ["chronyd", "-d", "-f", "/etc/chrony/chrony.conf"]

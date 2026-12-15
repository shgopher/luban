#!/bin/sh
/ws-server >/var/log/ws-server.log 2>&1 &
nginx -g 'daemon off;'

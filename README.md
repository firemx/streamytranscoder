# Streamy Transcoder

Streamy Transcoder owns Remapped Output jobs.

It accepts the Streamy backend worker contract on `/v1/jobs`, starts one
low-latency xcodecore job per remapped output, and reports runtime status back
to the backend.

## Environment

- `STREAMY_TRANSCODER_ADDR` listen address, default `127.0.0.1:9670`
- `STREAMY_TRANSCODER_TOKEN` optional bearer/shared token
- `STREAMY_TRANSCODER_BIN` default xcodecore binary, default `/opt/xcodecore/bin/xcodecore`
- `STREAMY_TRANSCODER_SRT_BIN` optional SRT-specific binary
- `STREAMY_TRANSCODER_RIST_BIN` optional RIST-specific binary
- `STREAMY_TRANSCODER_RTMP_BIN` optional RTMP-specific binary

## API

- `GET /health`
- `POST /v1/jobs`
- `GET /v1/jobs/{id}`
- `POST /v1/jobs/{id}/stop`
- `DELETE /v1/jobs/{id}`

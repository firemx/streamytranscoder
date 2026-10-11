# Streamy Transcoder

Run `go run -tags=streamychecks ./checks/regression` for destination safety
and connection-progress checks.

Streamy Transcoder owns Remapped Output jobs.

It accepts StreamyRuntime's worker contract on `/v1/jobs`, starts one
low-latency xcodecore job per remapped output, and reports runtime status
through Go to the backend. An unchanged request preserves the current process;
an updated request drains it before starting a replacement. EOF and failures
retry every two seconds until the job is stopped.

## Environment

- `STREAMY_TRANSCODER_ADDR` listen address, default `127.0.0.1:9670`
- `STREAMY_TRANSCODER_TOKEN` bearer token shared with StreamyRuntime (at least 32 characters)
- `STREAMY_TRANSCODER_BIN` default xcodecore binary, default `/opt/xcodecore/bin/xcodecore`
- `STREAMY_TRANSCODER_SRT_BIN` optional SRT-specific binary
- `STREAMY_TRANSCODER_RIST_BIN` optional RIST-specific binary
- `STREAMY_TRANSCODER_RTMP_BIN` optional RTMP-specific binary

## API

- `GET /health`
- `POST /v1/jobs`
- `GET /v1/jobs`
- `GET /v1/jobs/{id}`
- `POST /v1/jobs/{id}/stop`
- `DELETE /v1/jobs/{id}`

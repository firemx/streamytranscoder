# streamytranscoder

`streamytranscoder` is the external remapping/transcoding worker for Streamy Cloud.

It is intentionally scoped to cloud/server remapping jobs:

- RTMP, SRT, and RIST push outputs.
- Video/audio remapping and codec conversion.
- Process supervision and health reporting.
- A stable HTTP API so the worker can run on the same host today or a separate transcoding host later.

It intentionally excludes StreamyKaster endpoint/node features:

- No multicast output.
- No UDP/RTP output modes.
- No NIC binding or local network adapter selection.

## Run

```powershell
go run ./cmd/streamytranscoder
```

Environment:

- `STREAMY_TRANSCODER_ADDR`, default `:9670`
- `STREAMY_TRANSCODER_FFMPEG`, default `ffmpeg`

## API

- `GET /healthz`
- `GET /v1/capabilities`
- `POST /v1/jobs`
- `POST /v1/jobs/{id}/stop`
- `GET /v1/jobs/{id}`
- `GET /v1/jobs`

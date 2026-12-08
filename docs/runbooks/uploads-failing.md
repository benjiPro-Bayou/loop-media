# Uploads failing

**Signal:** `POST /v1/videos/uploads` or `/complete` returns 5xx, the
browser's PUT to MinIO fails, or `/complete` returns 422 for a size mismatch.

## Checks

1. `$DC ps minio minio-init`: MinIO healthy, setup exited 0.
2. Browser console: a CORS error on the PUT means the page origin is not in
   MinIO's `MINIO_API_CORS_ALLOW_ORIGIN`; a CSP error means the web client's
   `LOOP_UPLOAD_ORIGIN` is wrong.
3. `403 SignatureDoesNotMatch` or `RequestTimeTooSkewed`: clock skew, or
   `LOOP_S3_PUBLIC_URL` differs from the host the browser uses.
4. `403 AccessDenied` from core-api's own calls: the `core-api` MinIO user
   or its policy is missing; `$DC logs minio-init`.
5. Expired URL: presigned URLs live `LOOP_UPLOAD_URL_TTL` (15 minutes).
6. Disk: `docker system df`; MinIO stops writing when the volume is full.

## Fix

- Re-run setup: `$DC up --no-deps minio-init`.
- Fix the origin or public URL settings and recreate the affected service.
- Free disk or grow the volume.

**Escalate to:** platform engineer.

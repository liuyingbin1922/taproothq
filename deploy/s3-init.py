"""Create the S3 bucket (idempotent, SigV4) and wait until it answers HEAD 200."""

import datetime
import hashlib
import hmac
import os
import sys
import time
import urllib.error
import urllib.request

ENDPOINT = os.environ.get("S3_ENDPOINT", "http://s3:9090").rstrip("/")
BUCKET = os.environ.get("S3_BUCKET", "hire-resumes")
AK = os.environ["S3_ACCESS_KEY"]
SK = os.environ["S3_SECRET_KEY"]
REGION = os.environ.get("AWS_REGION") or os.environ.get("S3_REGION") or "us-east-1"
HOST = ENDPOINT.split("://", 1)[1]


def signed_request(method, path):
    now = datetime.datetime.now(datetime.UTC)
    amz_date = now.strftime("%Y%m%dT%H%M%SZ")
    date_stamp = now.strftime("%Y%m%d")
    payload_hash = hashlib.sha256(b"").hexdigest()
    canonical_headers = (
        f"host:{HOST}\nx-amz-content-sha256:{payload_hash}\nx-amz-date:{amz_date}\n"
    )
    signed_headers = "host;x-amz-content-sha256;x-amz-date"
    canonical_request = (
        f"{method}\n{path}\n\n{canonical_headers}\n{signed_headers}\n{payload_hash}"
    )
    scope = f"{date_stamp}/{REGION}/s3/aws4_request"
    to_sign = f"AWS4-HMAC-SHA256\n{amz_date}\n{scope}\n{hashlib.sha256(canonical_request.encode()).hexdigest()}"
    k_date = hmac.new(
        ("AWS4" + SK).encode(), date_stamp.encode(), hashlib.sha256
    ).digest()
    k_region = hmac.new(k_date, REGION.encode(), hashlib.sha256).digest()
    k_service = hmac.new(k_region, b"s3", hashlib.sha256).digest()
    k_signing = hmac.new(k_service, b"aws4_request", hashlib.sha256).digest()
    sig = hmac.new(k_signing, to_sign.encode(), hashlib.sha256).hexdigest()
    auth = f"AWS4-HMAC-SHA256 Credential={AK}/{scope}, SignedHeaders={signed_headers}, Signature={sig}"
    req = urllib.request.Request(
        f"{ENDPOINT}{path}",
        method=method,
        headers={
            "Authorization": auth,
            "x-amz-date": amz_date,
            "x-amz-content-sha256": payload_hash,
        },
    )
    return urllib.request.urlopen(req, timeout=10)


deadline = time.time() + 90
while True:
    try:
        try:
            with signed_request("PUT", f"/{BUCKET}") as r:
                print(f"PUT bucket {BUCKET}: HTTP {r.status}")
        except urllib.error.HTTPError as e:
            body = e.read().decode("utf-8", "replace")
            if e.code in (409, 403) and (
                "BucketAlreadyOwnedByYou" in body
                or "BucketAlreadyExists" in body
                or e.code == 409
            ):
                print(f"bucket {BUCKET} already exists (HTTP {e.code})")
            else:
                raise
        with signed_request("HEAD", f"/{BUCKET}") as r:
            print(f"HEAD bucket {BUCKET}: HTTP {r.status}")
        sys.exit(0)
    except (urllib.error.URLError, OSError, TimeoutError) as exc:
        if time.time() > deadline:
            print(f"s3-init failed: {exc}", file=sys.stderr)
            sys.exit(1)
        print(f"waiting for s3 at {ENDPOINT}: {exc}")
        time.sleep(2)

# Test certificates

Made for BinX's TLS tests only, and copied from the [postgres package's](https://github.com/binx-packages/postgres/tree/main/testdata). **They protect nothing**: the private key here is public on purpose, and the certificate is trusted only by `ca.pem`, a test certificate authority whose own private key was deleted after signing, so nothing else can ever be signed with it. Never trust `ca.pem` outside these tests.

| File | What it is |
|---|---|
| `ca.pem` | "BinX Test CA" (valid until 2126) |
| `server.pem`, `server.key` | ECDSA P-256 certificate for `localhost` and `127.0.0.1`: the pretend collector in `export_test.bx` serves HTTPS with it |

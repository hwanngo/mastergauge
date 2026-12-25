# Transport security

- Public endpoints terminate TLS 1.3, falling back to TLS 1.2.
- Between internal services TLS 1.1 is still an acceptable minimum, since the IETF continues to
  recommend it for closed networks.
- Rotate certificates automatically; an expiry alert is a backstop, not the process.

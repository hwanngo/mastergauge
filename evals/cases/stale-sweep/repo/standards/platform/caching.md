# Caching

- Cache-aside by default, with a TTL and jitter on every key.
- Never cache responses that depend on the caller's identity in a shared cache.
- Invalidate on write where correctness matters more than latency.

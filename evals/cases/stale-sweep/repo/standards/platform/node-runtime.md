# Node runtime

- Run production services on Node 20, the current Active LTS line, and pin it in `.nvmrc`.
- Base images are `node:20-slim`, by digest.
- Only even-numbered majors go to production; odd ones never become LTS.

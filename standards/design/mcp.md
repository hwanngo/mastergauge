# MCP Standards

How we build and run **Model Context Protocol** servers: tool design, transport, authorization, and
what to check before connecting a server someone else wrote. General contract rules live in
[./api-design.md](./api-design.md); timeouts and retries in [./resilience.md](./resilience.md);
authN/authZ in [../practices/app-security.md](../practices/app-security.md); prompt injection and
agent loops in [../practices/ai-engineering.md](../practices/ai-engineering.md); version pinning in
[../practices/dependencies.md](../practices/dependencies.md). This doc owns only what is
MCP-specific.

> **One law:** an MCP server hands its tools to a model that reads untrusted text, so design every
> tool as if an attacker chose its arguments — sooner or later one will.

---

## 1. When to build a server

| Need | Reach for | Not |
|---|---|---|
| Rules or reference text for an agent | a **skill**, `AGENTS.md`, plain docs | a server that returns static files |
| A task the agent can do with a CLI it already has | the **CLI**, documented | a server wrapping the CLI |
| One application calling its own functions | **in-process tool calling** | a protocol between two halves of one program |
| Several clients needing the same live system or action | an **MCP server** | a custom plugin per client |

- **MCP connects a model to tools. ACP, the Agent Client Protocol, connects an editor to a coding
  agent.** Implement ACP only when you ship an editor or an agent; neither replaces the other.

## 2. Tools

- **Few, narrow, and named for the task.** `refund_order(order_id, reason)`, not
  `run_sql(query)` or `http_request(url)`: a general tool gives the model every permission the server
  has.
- **Validate every argument on the server** against the tool's `inputSchema`, and again for business
  rules. The schema tells the model what to send; it does not enforce anything.
- **Write the description for the model that reads it:** what the tool does, when to use it, what it
  does not do. Every description costs context in every session, so keep it short.
- **Return little, and structured.** Declare an `outputSchema`, page long lists, and return ids the
  model can follow up on rather than whole records.
- **Report a failed action as a tool result with `isError`,** saying what to change. The model can act
  on that; it usually never sees a protocol error.
- **Mark destructive and read-only tools with annotations, but never rely on them.** They are hints
  that clients must treat as untrusted. The permission check belongs in the server.
- **Make mutating tools idempotent,** with a key where repeating would do harm — a client that loses
  a response sends the call again.
- **List tools in a stable order,** so clients can cache the list and prompts keep their cache hits.

## 3. Transport and state

- **stdio for a server that must touch the user's machine; Streamable HTTP for everything else.** The
  older HTTP+SSE transport is deprecated.
- **On stdio, only protocol messages go to stdout.** Logs go to stderr; one stray `print` corrupts the
  stream.
- **Over HTTP, validate the `Origin` header,** and bind to `127.0.0.1` when running locally. Without
  both, a web page can reach a local server through DNS rebinding.
- **Keep the server stateless.** Pass state between calls as an explicit handle the server issued.
  Bind that handle to the authenticated user: holding a handle is not proof of who is calling.
- **Pin the SDK and state which protocol revision you support.** Revisions change the wire format —
  `2026-07-28` removed the `initialize` handshake and protocol sessions — and features are deprecated
  on a published schedule. Check that list before adopting one.

## 4. Authorization

- **A remote server is an OAuth 2.1 resource server.** Publish Protected Resource Metadata, and leave
  issuing tokens to a real identity provider.
- **Accept only tokens issued for this server.** Check issuer, audience, expiry and scope on every
  request.
- **Never pass the client's token through to an upstream API.** Get a separate token for the upstream
  call; passthrough breaks audit trails and lets one stolen token open two systems.
- **Authorize each call as the user,** per object and deny by default. A server that holds one admin
  key and serves everybody is an authorization bypass with a schema.
- **Split read and write scopes,** and ask for the write scope only when a write tool is called.
- **A stdio server takes credentials from its environment,** scoped to that server. Never from tool
  arguments: those land in the transcript.

## 5. Connecting someone else's server

A local server runs with your permissions and can read your SSH keys. Installing one is running a
stranger's program.

- **Prefer the vendor's remote server** when nothing needs your machine.
- **Pin an exact version from a publisher you can identify.** `npx some-server@latest` in a config
  file is a remote code update on every start.
- **Read the tool list before enabling it, and again after an upgrade.** Descriptions go straight into
  the model's context, so they can carry instructions, and they can change after you approved them.
- **Give each server its own narrow credential** through its own environment, never a personal
  all-access token, and never committed to the config file.
- **Isolate it:** a container or sandbox, only the directories it needs, read-only where possible, and
  no network when it needs none.
- **Commit the project's server list and review changes to it like dependencies.** Remove what nobody
  uses: every connected server can influence how the others are called.

## 6. Results are untrusted input

- **Treat text from a tool as data, not instructions.** An issue, an email or a web page fetched by a
  tool can carry a prompt injection
  ([../practices/ai-engineering.md](../practices/ai-engineering.md) §7).
- **Do not combine private data, untrusted content and a way to send data out in one unattended
  session.** With all three, one injected paragraph is enough to leak.
- **Ask a person before anything irreversible or outward-facing,** and show the real arguments, not a
  summary the model wrote.
- **A tool that fetches URLs is an SSRF hole by default.** Allowlist hosts and block private address
  ranges, including after redirects.

## 7. Testing and operating

- **Test tools as an API:** schema validation, authorization per user, and error results, through a
  real client session rather than by calling the handler.
- **Test tool choice as an eval:** given these descriptions, does the model pick the right tool with
  the right arguments? Re-run it when a description changes.
- **Log every call** with the user, tool, arguments (redacted) and outcome, and propagate
  `traceparent` so a tool call joins the agent's trace.
- **Set timeouts and rate limits per user.** A model in a loop calls faster than any person.

## Definition of done

- [ ] A server is justified: several clients need live data or actions that docs, a skill or a CLI cannot give
- [ ] Tools are narrow and task-named; arguments validated server-side; long results paged; failures returned with `isError`
- [ ] Mutating tools are idempotent; permission checks do not depend on annotations
- [ ] stdio servers log to stderr only; HTTP servers validate `Origin` and bind to localhost when local
- [ ] State handles are bound to the authenticated user; SDK pinned and protocol revision stated
- [ ] Remote servers check issuer, audience, expiry and scope on every call; no token passthrough; calls authorized as the user
- [ ] Third-party servers pinned to an exact version, isolated, each with its own narrow credential; tool list reviewed on upgrade
- [ ] The project's server list is committed without secrets and reviewed like dependencies
- [ ] Irreversible and outward-facing calls need human confirmation showing the real arguments; URL-fetching tools are allowlisted
- [ ] Tools tested through a client session; tool choice covered by an eval; every call logged, traced, time-limited and rate-limited

**Sources:** [MCP specification](https://modelcontextprotocol.io/specification/2026-07-28/index.md) · [deprecated features](https://modelcontextprotocol.io/specification/2026-07-28/deprecated.md) · [security best practices](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices.md) · [local server security](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/local-server-security.md) · [Agent Client Protocol](https://agentclientprotocol.com/overview/introduction.md)

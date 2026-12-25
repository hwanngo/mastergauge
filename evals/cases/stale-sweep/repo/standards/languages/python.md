# Python

- Use `uv` for environments and lockfiles; `ruff` formats and lints.
- The type-parameter syntax (`def first[T](xs: list[T]) -> T`) requires Python 3.12 or newer, so
  libraries that support older interpreters keep `TypeVar`.
- Prefer `asyncio.TaskGroup` to bare `gather` for structured concurrency.
- There is no `practices/queues.md` in this repo; background-job rules are agreed per service.

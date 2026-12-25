# PostgreSQL

- The default isolation level is READ COMMITTED. Ask for `REPEATABLE READ` or `SERIALIZABLE`
  explicitly where a transaction reads the same rows twice.
- Partition large append-only tables declaratively; the syntax has been there since PostgreSQL 10.
- Build indexes on live tables with `CREATE INDEX CONCURRENTLY`, outside a transaction block.

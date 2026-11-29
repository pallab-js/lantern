# HTTPQL

Lantern's history query language. The syntax is compatible in spirit with
Caido's documented HTTPQL so muscle memory transfers, but this is an independent
implementation.

## Grammar

```
expr    := or
or      := and ( "OR" and )*
and     := atom ( "AND" atom )*          # AND binds tighter than OR
atom    := "(" expr ")" | clause
clause  := ns "." field op value | "preset:" (name | alias)
ns      := "req" | "resp"
op      := eq | ne | gt | gte | lt | lte | like | nlike | regex | nregex | cont | ncont
value   := "string" | integer
```

## Fields

First release: `req.host`, `req.port`, `req.method`, `req.path`, `req.ext`,
`req.raw`, `resp.code`, `resp.raw`. Later: `req.created_at`, `resp.roundtrip`,
`resp.length`.

## Examples

```
req.host = "example.com" AND resp.code = 200
req.method = "POST" AND req.path CONTAINS "login"
resp.code >= 400 OR req.host LIKE "%.internal"
preset:admin
```

## Compilation

The AST compiles to **parameterized SQL** (`host = ?`, `LIKE`, `REGEXP` via a
registered Go function, `raw` via the FTS index with a fallback scan). User
values are **never** string-concatenated into SQL.

## Errors

Parse errors carry column positions so the UI can underline them. The parser is
covered by 100+ table-driven tests and a native Go fuzz test asserting it never
panics and always yields valid SQL or a typed error.
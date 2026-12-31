# primebrick-v3-core-go

The pure-logic core of the Primebrick Go lane — the contractual value model
and the **ext-json wire codec**, ported byte-exact from the TypeScript
reference (`@primebrick/core`).

```go
go get github.com/michaelsogos/primebrick-v3-core-go/v3@v3.0.0
```

## What it gives you

**Strict parsing that JavaScript wishes it had** — duplicate keys rejected
at any depth (native `JSON.parse` silently last-wins), trailing commas
rejected, positions in every error:

```go
v, err := core.ParseExtJSON(`{"id":9007199254740993,"price":1.5}`)
// the tree is TYPED — closed Kind-discriminated immutable Values, never any:
// integers materialize as KindBigInt — exact at ANY precision, even beyond 2^53
// non-integral floats stay KindNumber — the discrimination is compile-time visible
obj, _ := v.AsObject()
id, ok := obj.MustGet("id").AsBigInt() // comma-ok: false for every other kind, ever
```

**The numeric contract, honestly** — integer-valued numbers become
bigint kind even in disguise (`1e3` → 1000, `1.0` → 1); inside an RFC7807
problem-details object an integer `status` stays number kind, because HTTP
statuses are never domain integers. The value model is a closed typed union
(`core.Value` + `core.Kind`) — unsupported Go types are compile errors, not
runtime panics.

**Byte-exact serialization** — bigints as bare digits at arbitrary
precision, floats printed exactly as JavaScript does (measured
digit-identical over 250k doubles), object keys in insertion order:

```go
core.SerializeExtJSON(v)       // {"id":9007199254740993,"price":1.5}
core.SerializeExtJSONIndent(v, 2) // the reference `space` parameter, ECMA-exact
```

## Dependencies

One, internal: [`primebrick-decimal-go`](https://github.com/michaelsogos/primebrick-decimal-go)
(the exact decimal type the codec serializes). Nothing else, ever — the
dependency graph is enforced by the chain.

## Documentation

- `AGENTS.md` — the authoring contract (chain, gitflow, invariants)
- The wire contract itself lives in `primebrick-v3-fabric-spec` — this
  library is measured byte-exact against its frozen golden corpus through
  the central conformance harness

## License

MIT

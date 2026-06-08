# ADR-002: Object Key Naming Strategy

**Date:** 2024-01-15  
**Status:** Accepted

## Context

S3/MinIO object keys must be collision-resistant, human-readable, and support long-term scalability with predictable listing patterns.

## Decision

All artifact keys follow the pattern:

```
artifacts/{year}/{month}/{day}/{uuid}/{sanitized-original-filename}
```

Example:
```
artifacts/2024/01/15/550e8400-e29b-41d4-a716-446655440000/myapp_1.0.0_amd64.deb
```

**Rationale:**

| Component | Reason |
|---|---|
| `artifacts/` prefix | Separates artifact objects from potential future object types in the same bucket |
| `{year}/{month}/{day}/` | Enables time-based listing, lifecycle policies, and partitioning; lexicographic order matches chronological order |
| `{uuid}/` | UUIDv4 guarantees no collisions even for identical filenames uploaded concurrently |
| `{filename}` | Preserves human-readable name for discoverability; spaces replaced with `_` |

## Alternatives Considered

- **Hash-only key** (`sha256/{hash}`): collision-resistant but loses time information and makes listing by date impossible.
- **Flat key** (`{filename}`): human-readable but causes collisions for same-named files.
- **Timestamp + filename** (`{timestamp}/{filename}`): readable but still susceptible to collisions under concurrent load.

## Consequences

✓ Zero collision probability for concurrent uploads of identically-named artifacts.  
✓ Objects sort chronologically in list output.  
✓ Simple lifecycle rules can target `artifacts/{year}/` prefixes.  
✓ Original filename is preserved and visible without metadata lookup.

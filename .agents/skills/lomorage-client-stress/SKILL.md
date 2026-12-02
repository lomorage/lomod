---
name: lomorage-client-stress
description: Stress-test Lomorage mobile client batching and lomod compatibility using synthetic large libraries and an isolated local candidate server. Use for payload-size regressions, album sync throughput, retries, and release compatibility checks without using a real phone library.
---

# Lomorage client stress testing

Exercise the current client's request generation and verify the matching server-side effect. Start with the real synchronization service and synthetic sources for device media and local backup records. Measure serialized request bytes and item counts at the transport boundary. A hand-built oversized body tests the server boundary and does not establish what a client sends.

## Album sync

Run the bundled replay with an already built lomod candidate and a lomo-mobile checkout with Node.js 20+ and installed dependencies. Inherit the native runtime environment needed by the executable, including libvips and media tool paths.

```sh
python scripts/stress-album.py --server PATH_TO_LOMOD --client PATH_TO_LOMO_MOBILE --assets 20000 --clients 2
```

The runner starts a fresh local server and creates synthetic accounts and asset rows in a temporary SQLite database. It executes the checkout's PhoneAlbumService and RemoteAlbumService, with fixtures for the phone media library and local asset database and real HTTP to the candidate. It checks that every expected membership persisted, then reruns the sync to establish that it adds nothing on retry. It reports per-client batch counts, maximum request bytes and items, HTTP statuses, p95 write latency, and first-sync duration. The runner accepts no remote server URL and stops the candidate process on exit.

## Scope and reporting

- Record the client and server revisions, fixture size, concurrency, and platform. Give both payload sizes and completion results. Treat timings as local measurements.
- Use synthetic photos and records. Keep the test server, accounts, ports, and storage isolated. Avoid changes to production services or real phone accounts, media, and backup settings.
- This replay covers the client sync code and server HTTP/SQLite behavior. It substitutes the platform media source and HTTP adapter, so it does not verify native permissions, foreground/background behavior, or a released binary. Use a separate device app instance only when those are in scope.
- For other paths such as AI metadata, find the current client's batch construction and seed its native or local data source. Capture the real outgoing payload and verify persisted results. Keep explicit server-limit tests separate from compatibility conclusions.

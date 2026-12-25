# Benchmarks

What the gateways cost beside the libraries under them. Every server gives the
same answers to the same load, and may use four threads; the baselines do
nothing but answer.

```sh
(cd bench/go && GOWORK=off go build -o ../../target/bench-go ./cmd/server)
(cd bench/go && GOWORK=off go build -o ../../target/bench-load ./cmd/load)
(cd bench/rust && cargo build --release --target-dir ../../target/bench-rust)
bench/run.sh rust-gateway http 100      # HTTP requests on 100 connections
bench/run.sh go-gateway echo 1000       # 1,000 sockets with one call each
bench/run.sh go-channels echo 10 100    # 1,000 calls on 10 sockets
bench/run.sh rust-gateway feed 25000    # 25,000 listeners
```

## What is measured

| Scenario | On the wire |
|---|---|
| `http` | `GET /v1/items/one`, answered with 200 and about 120 bytes of JSON, on connections that are kept |
| `echo` | A bidirectional call at `/v1/echo`: the client sends a message of about 130 bytes and sends the next when it comes back |
| `echo` on channels | The same calls, 100 to a socket at `/v1/channels` ([README 6.5](../README.md)) |
| `feed` | A server stream at `/v1/feed:watch`: one message a second to every listener |

CPU and memory are the server process's own, read from `ps`; memory leaves out
the kernel's socket buffers. Latency is seen from the client.

## Results

December 2026, one laptop: Apple M3 Max, 14 cores, 36 GB, macOS, over loopback
without TLS. **The machine was busy with other work** (a load average of 45 to
132), so a quiet one would give higher rates and lower latencies, and a difference of less than
about 20 % between two rows is noise. CPU per message is the steadier number.
Medians of four interleaved runs of 8 seconds (three at 10,000 connections, two
at 25,000).

**HTTP, 100 connections**

| Server | Per second (lowest–highest) | CPU each | p50 | p99 |
|---|--:|--:|--:|--:|
| Go `net/http` alone | 67k (52k–89k) | 16.6 µs | 0.9 ms | 9.4 ms |
| **Go gateway** | 58k (28k–64k) | 22.1 µs | 1.0 ms | 11 ms |
| Rust `hyper` alone | 93k (80k–98k) | 9.7 µs | 0.8 ms | 5.6 ms |
| **Rust gateway** | 91k (71k–104k) | 12.0 µs | 0.8 ms | 5.6 ms |

**WebSocket echo, 1,000 calls at once**

| Server | Per second (lowest–highest) | CPU each | p50 | p99 |
|---|--:|--:|--:|--:|
| Go `gorilla/websocket` alone | 105k (98k–117k) | 11.6 µs | 7.7 ms | 46 ms |
| **Go gateway** | 91k (78k–93k) | 17.4 µs | 8.4 ms | 61 ms |
| Rust `tokio-tungstenite` alone | 102k (93k–130k) | 11.0 µs | 6.8 ms | 55 ms |
| **Rust gateway** | 88k (78k–95k) | 16.4 µs | 7.3 ms | 64 ms |
| **Go gateway, channels** | 417k (394k–629k) | 4.1 µs | 1.6 ms | 13 ms |
| **Rust gateway, channels** | 573k (561k–673k) | 3.3 µs | 1.3 ms | 9.4 ms |

**Connections that listen, one message a second each**

| Server | Connections | Memory each | CPU per message | p50 | p99 |
|---|--:|--:|--:|--:|--:|
| Go `gorilla/websocket` alone | 10,000 | 23 KB | 9.5 µs | 40 ms | 67 ms |
| **Go gateway** | 10,000 | 59 KB | 11.3 µs | 42 ms | 63 ms |
| Rust `tokio-tungstenite` alone | 10,000 | 130 KB | 11.5 µs | 46 ms | 84 ms |
| **Rust gateway** | 10,000 | 41 KB | 14.0 µs | 46 ms | 80 ms |
| Go `gorilla/websocket` alone | 25,000 | 23 KB | 10.2 µs | 103 ms | 285 ms |
| **Go gateway** | 25,000 | 57 KB | 11.6 µs | 103 ms | 294 ms |
| Rust `tokio-tungstenite` alone | 25,000 | 130 KB | 15.4 µs | 134 ms | 373 ms |
| **Rust gateway** | 25,000 | 40 KB | 13.8 µs | 107 ms | 260 ms |

At 50,000 connections the Rust gateway held them all on 1.5 GB (31 KB each) and
delivered to everyone with a p99 of 1 s, in two runs. **Neither Go server
completed that run on this machine**, the plain gorilla one included: the process
stopped with `runtime: failed to create new OS thread`. That is a limit macOS
sets on a process and not the gateway's, and a Linux server is where to look at
such numbers.

### What writing together is worth

Channels share a socket, so the writer sends what several calls have ready in one
write. Measured with and without it, 1,000 calls on 10 sockets:

| Runtime | One write each | Gathered |
|---|--:|--:|
| Go | 232k/s, 8.5 µs | 589k/s, 4.6 µs |
| Rust | 324k/s, 7.4 µs | 581k/s, 2.9 µs |

In Go the writer gives the other calls one turn first, which costs a socket with
a single call about a tenth more CPU, so only channels do it.

## Beside published figures

These are not the same measurement: theirs are servers and fleets in production,
with TLS, networks and real work, and ours is a laptop. They say what order of
size matters, not who is faster.

| Who | What they published |
|---|---|
| [Netflix, Pushy](https://www.infoq.com/news/2024/09/netflix-pushy-websocket) | 200,000 connections to a node on average, with room for 400,000 |
| [Uber, RAMEN](https://www.uber.com/en-US/blog/real-time-push-platform/) | Over 1.5 million connections and 250,000 messages a second, over the whole fleet |
| LinkedIn, instant messaging | 100,000 connections to a node of 64 GB, over server-sent events |
| [Phoenix](https://www.phoenixframework.org/blog/the-road-to-2-million-websocket-connections) | 2 million connections on one server of 40 cores and 128 GB |

At the memory measured here, 200,000 connections would need about 8 GB in Rust
and 11 GB in Go, before TLS and the application's own state. That is arithmetic
and not a test: nothing above 50,000 connections was run.

// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

//! The Rust side of the benchmark: the gateway, or the same two endpoints
//! written straight on tokio-tungstenite.
//!
//! `transcode-bench MODE PORT PORTS BROADCAST_MS THREADS`

mod gateway;
#[allow(dead_code, unused_imports)] // The tables hold more than a benchmark uses.
mod generated;
mod plain;

use std::time::{Duration, SystemTime, UNIX_EPOCH};
use tokio::net::TcpListener;
use tokio::sync::broadcast;

/// A broadcast message, shared by every subscriber.
pub type Message = std::sync::Arc<str>;

/// The body of the plain HTTP request.
pub fn item(name: &str) -> String {
    format!(r#"{{"name":"{name}","p":"{}"}}"#, "x".repeat(96))
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let number = |i: usize, or: u64| args.get(i).and_then(|a| a.parse().ok()).unwrap_or(or);
    let mode = args.first().map_or("gateway", String::as_str).to_owned();
    let (port, ports) = (number(1, 9200) as u16, number(2, 1) as u16);
    let (every, threads) = (
        Duration::from_millis(number(3, 1000)),
        number(4, 4) as usize,
    );
    tokio::runtime::Builder::new_multi_thread()
        .worker_threads(threads)
        .enable_all()
        .build()
        .expect("a runtime")
        .block_on(run(mode, port, ports, every));
}

async fn run(mode: String, port: u16, ports: u16, every: Duration) {
    let (feed, _) = broadcast::channel::<Message>(16);
    let gateway = gateway::new(feed.clone());
    for port in port..port + ports {
        let listener = TcpListener::bind(("127.0.0.1", port))
            .await
            .expect("a free port");
        match mode.as_str() {
            "gateway" => tokio::spawn(gateway::serve(listener, gateway.clone())),
            "hyper" => tokio::spawn(plain::serve_http(listener)),
            _ => tokio::spawn(plain::serve(listener, feed.clone())),
        };
    }
    let padding = "x".repeat(96);
    let mut tick = tokio::time::interval(every);
    loop {
        tick.tick().await;
        let now = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("after 1970");
        let _ = feed.send(format!(r#"{{"t":{},"p":"{padding}"}}"#, now.as_nanos()).into());
    }
}

// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

//! The baseline on tokio-tungstenite: no routing table, no status, no flow
//! control, no pings, no limits.

use crate::Message as Broadcast;
use futures_util::{SinkExt, StreamExt};
use hyper::body::Incoming;
use hyper::header::CONTENT_TYPE;
use hyper::server::conn::http1;
use hyper::service::service_fn;
use hyper_util::rt::TokioIo;
use std::sync::{Arc, Mutex};
use tokio::net::TcpListener;
use tokio::sync::broadcast::{Sender, error::RecvError};
use tokio_tungstenite::accept_hdr_async;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::tungstenite::handshake::server::{Request, Response};

pub async fn serve(listener: TcpListener, feed: Sender<Broadcast>) {
    loop {
        let Ok((stream, _)) = listener.accept().await else {
            continue;
        };
        let _ = stream.set_nodelay(true);
        let feed = feed.clone();
        tokio::spawn(async move {
            let path = Arc::new(Mutex::new(String::new()));
            let seen = Arc::clone(&path);
            #[allow(clippy::result_large_err)]
            let note = move |request: &Request, response: Response| {
                *seen.lock().expect("one user") = request.uri().path().to_owned();
                Ok(response)
            };
            let Ok(mut ws) = accept_hdr_async(stream, note).await else {
                return;
            };
            if *path.lock().expect("one user") == "/v1/echo" {
                while let Some(Ok(message)) = ws.next().await {
                    if message.is_text() && ws.send(message).await.is_err() {
                        return;
                    }
                }
                return;
            }
            let mut messages = feed.subscribe();
            loop {
                tokio::select! {
                    message = messages.recv() => match message {
                        Ok(message) => {
                            if ws.send(Message::text(message.as_ref())).await.is_err() {
                                return;
                            }
                        }
                        Err(RecvError::Lagged(_)) => {}
                        Err(RecvError::Closed) => return,
                    },
                    incoming = ws.next() => if !matches!(incoming, Some(Ok(_))) { return },
                }
            }
        });
    }
}

/// The plain HTTP request, straight on hyper: a match on the path and no more.
pub async fn serve_http(listener: TcpListener) {
    loop {
        let Ok((stream, _)) = listener.accept().await else {
            continue;
        };
        let _ = stream.set_nodelay(true);
        tokio::spawn(async move {
            let service = service_fn(|request: hyper::Request<Incoming>| async move {
                let name = request.uri().path().trim_start_matches("/v1/").to_owned();
                hyper::Response::builder()
                    .header(CONTENT_TYPE, "application/json")
                    .body(crate::item(&name))
            });
            let _ = http1::Builder::new()
                .serve_connection(TokioIo::new(stream), service)
                .await;
        });
    }
}

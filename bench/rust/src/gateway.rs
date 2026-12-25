// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

//! The gateway, passing messages through without decoding them: what is measured
//! is the gateway and not a JSON library, which the plain server does not run
//! either.

use crate::Message;
use crate::generated::{
    CHANNEL_PATH, CLOSE_CODES, CODECS, DOMAIN, METHODS, ROUTES, STATUS_HEADERS, STATUSES,
};
use hyper::header::CONTENT_TYPE;
use hyper::server::conn::http1;
use hyper::service::service_fn;
use hyper_util::rt::TokioIo;
use tokio::net::TcpListener;
use tokio::sync::broadcast::{Sender, error::RecvError};
use transcode::codec::CodecRegistry;
use transcode::error::Result;
use transcode::gateway::{Call, Dispatcher, Duplex, Gateway, Reply, Stream};
use transcode::route::{MethodInfo, RouteTable};

pub struct Service {
    feed: Sender<Message>,
}

impl Dispatcher for Service {
    async fn dispatch(&self, call: &Call<'_>) -> Result<Reply> {
        let body = crate::item(call.capture("name")?);
        Ok(Reply::unnamed(body).with_header(CONTENT_TYPE, "application/json"))
    }

    async fn dispatch_stream(&self, _: &Call<'_>, out: &mut Stream<'_>) -> Result<()> {
        let mut messages = self.feed.subscribe();
        loop {
            match messages.recv().await {
                Ok(message) => out.send_encoded(message.as_bytes()).await?,
                Err(RecvError::Lagged(_)) => {}
                Err(RecvError::Closed) => return Ok(()),
            }
        }
    }

    async fn dispatch_duplex(&self, _: &Call<'_>, conn: &mut Duplex<'_>) -> Result<()> {
        while let Some(message) = conn.recv().await? {
            conn.send_encoded(&message).await?;
        }
        Ok(())
    }

    fn supports_websocket(&self, _: &MethodInfo) -> bool {
        true
    }
}

pub fn new(feed: Sender<Message>) -> Gateway<Service> {
    let table = RouteTable::with_methods(ROUTES, METHODS)
        .with_statuses(STATUSES, STATUS_HEADERS)
        .with_close_codes(CLOSE_CODES)
        .with_channels(CHANNEL_PATH);
    Gateway::builder(table, CodecRegistry::new(CODECS), Service { feed }, DOMAIN).build()
}

pub async fn serve(listener: TcpListener, gateway: Gateway<Service>) {
    loop {
        let Ok((stream, _)) = listener.accept().await else {
            continue;
        };
        let _ = stream.set_nodelay(true);
        let gateway = gateway.clone();
        tokio::spawn(async move {
            let service = service_fn(move |request| {
                let gateway = gateway.clone();
                async move { Ok::<_, std::convert::Infallible>(gateway.handle(request).await) }
            });
            let _ = http1::Builder::new()
                .serve_connection(TokioIo::new(stream), service)
                .with_upgrades()
                .await;
        });
    }
}

//! Routing of an upgrade request (README 6.4.2).
//!
//! An upgrade request is a `GET` by RFC 6455, but the binding of a streaming
//! method may name another HTTP method, so it is matched by path among the
//! streaming methods only. What follows the match is the `websocket` feature's:
//! without it the request is answered `501 WEBSOCKET_NOT_BUILT`.

use super::body::Sink;
use super::pipeline::Inner;
use crate::error::Error;
use crate::route::{CaptureError, MethodInfo, Resolution, Route};
use http::header::{self, HeaderMap, HeaderName};
use http::request::Parts;
use std::collections::HashMap;
use std::sync::Arc;
use std::time::Instant;

use super::Dispatcher;

/// The tokens of every line of a list header, split on commas.
pub(super) fn tokens<'a>(
    headers: &'a HeaderMap,
    name: &HeaderName,
) -> impl Iterator<Item = &'a str> {
    headers
        .get_all(name)
        .into_iter()
        .filter_map(|value| value.to_str().ok())
        .flat_map(|line| line.split(','))
        .map(|token| token.trim_matches([' ', '\t']))
        .filter(|token| !token.is_empty())
}

/// Whether the request asks for a WebSocket upgrade: `Upgrade` names it.
pub(super) fn is_upgrade(headers: &HeaderMap) -> bool {
    tokens(headers, &header::UPGRADE).any(|token| token.eq_ignore_ascii_case("websocket"))
}

/// The streaming method an upgrade request reached.
#[derive(Debug)]
#[cfg_attr(not(feature = "websocket"), allow(dead_code))]
pub(super) struct Routed {
    pub(super) method: &'static MethodInfo,
    pub(super) route: &'static Route,
    /// Decoded now, reported at step 5 so the order of failures holds.
    pub(super) captures: Result<HashMap<&'static str, String>, CaptureError>,
}

/// Step 1 of README 6.4.3, and what the build does with the result.
pub(super) async fn serve<D: Dispatcher>(
    inner: &Arc<Inner<D>>,
    parts: Parts,
    started: Instant,
    sink: &mut Sink,
) {
    let domain = inner.domain;
    let path = parts.uri.path();
    let Some(matched) = inner.table.resolve_streaming(path) else {
        // No streaming binding: routed as an ordinary GET (6.4.2).
        let err = match inner.table.resolve("GET", path) {
            Resolution::Matched(found) => match inner.table.method(found.route.handler) {
                Some(method) => {
                    let err = Error::websocket_not_supported(domain, method.full_name);
                    return inner.reject(sink, err, Some(method)).await;
                }
                None => Error::binding_mismatch(found.route.template, domain, ""),
            },
            Resolution::MethodNotAllowed { allow } => {
                Error::method_not_allowed("GET", &allow, domain)
            }
            Resolution::NotFound => Error::route_not_found(path, domain),
        };
        return inner.reject(sink, err, None).await;
    };
    let route = matched.route;
    let Some(method) = inner.table.method(route.handler) else {
        let err = Error::binding_mismatch(route.template, domain, "");
        return inner.reject(sink, err, None).await;
    };
    let captures = matched.captures().map(|found| {
        found
            .into_iter()
            .map(|(f, v)| (f, v.into_owned()))
            .collect()
    });
    let routed = Routed {
        method,
        route,
        captures,
    };

    #[cfg(feature = "websocket")]
    super::websocket::serve(inner, parts, routed, started, sink).await;
    #[cfg(not(feature = "websocket"))]
    {
        let _ = (parts, started, routed.captures);
        let err = Error::websocket_not_built(domain, method.full_name);
        inner.reject(sink, err, Some(method)).await;
    }
}

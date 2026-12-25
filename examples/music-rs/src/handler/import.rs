//! The client-streaming method, served over WebSocket only (README §6.4).
//!
//! It runs after the `101`, so every failure here is the status frame that ends
//! the call and never an HTTP status. What the URL alone can get wrong is
//! checked before that, in the dispatcher's `preflight`.

use super::call::generated_id;
use crate::generated::DOMAIN;
use crate::model::Availability;
use crate::requests::ImportTracksRequest;
use crate::store::{Catalog, parse_duration};
use bytes::BytesMut;
use transcode::codec::{Decode, Encode, JsonCodec};
use transcode::error::{FieldViolation, Result};
use transcode::gateway::{Call, Duplex};

/// `POST /v1/{parent=artists/*}/tracks:import`
pub(super) async fn import(
    catalog: &Catalog,
    call: &Call<'_>,
    conn: &mut Duplex<'_>,
) -> Result<()> {
    let codec = JsonCodec::new();
    let fail = |err: transcode::codec::CodecError| {
        Box::new(err.into_gateway_error(DOMAIN, call.method.full_name))
    };

    let parent = call.capture("parent")?;
    let mut batch = call.rpc(catalog.new_import(parent))?;
    while let Some(raw) = conn.recv().await? {
        let message: ImportTracksRequest = codec.decode(&raw).map_err(fail)?;
        let violations = violations(&message);
        if !violations.is_empty() {
            return Err(call.invalid(violations));
        }
        let mut track = message.track;
        track.name = format!("{parent}/tracks/{}", generated_id(&track.title));
        call.rpc(batch.add(track))?;
    }

    // Encoded before the tracks are stored: a call that cannot answer must not
    // have changed anything.
    let mut buf = BytesMut::new();
    codec.encode(&batch.summary(), &mut buf).map_err(fail)?;
    call.rpc(catalog.commit(batch))?;
    conn.send_encoded(&buf).await
}

/// What is wrong with one message of the stream.
fn violations(message: &ImportTracksRequest) -> Vec<FieldViolation> {
    let mut out = Vec::new();
    let mut refuse = |field: &str, description: &str, reason: &str| {
        out.push(FieldViolation {
            field: field.into(),
            description: description.into(),
            reason: reason.into(),
        });
    };

    if !message.parent.is_empty() {
        refuse(
            "parent",
            "Bound by the URL, so a message must not set it.",
            "BOUND_BY_PATH",
        );
    }
    let track = &message.track;
    if track.title.is_empty() {
        refuse("track.title", "Required.", "REQUIRED_FIELD");
    }
    if !track.duration.is_empty() && parse_duration(&track.duration).is_none_or(|n| n <= 0) {
        refuse(
            "track.duration",
            "Must be greater than zero.",
            "INVALID_VALUE",
        );
    }
    if track.availability == Availability::Unavailable {
        refuse(
            "track.availability",
            "A withdrawn track cannot be imported.",
            "INVALID_VALUE",
        );
    }
    out
}

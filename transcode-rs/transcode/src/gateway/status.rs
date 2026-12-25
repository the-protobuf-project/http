//! Resolving the status of a call (README 5.2).
//!
//! The runtime reads the numbers a generated status table carries and never
//! `http.yaml`, so the Go and Rust runtimes agree by construction.

use crate::error::{Code, Error};
use crate::route::{CODES, MethodInfo, RouteTable, StatusTable};
use http::{HeaderMap, HeaderName, HeaderValue, StatusCode};

/// How a call ended, in every form a transport needs.
#[derive(Debug, Clone)]
pub struct CallStatus {
    /// The gRPC code, `Ok` for a call that succeeded.
    pub code: Code,
    /// The HTTP status the call has or would have had: the success status for
    /// `Ok`, the resolved status of the failure otherwise.
    pub http: StatusCode,
    /// The WebSocket close code (README 6.4.8): `close[code]` of the method's
    /// table, `1000` for `Ok`.
    pub close: u16,
    /// The README 5.1 error object with its status resolved, so its envelope
    /// `code` is [`CallStatus::http`]; `None` for `Ok`.
    pub error: Option<Error>,
}

/// For a method and a result, the gRPC code, the HTTP status, the close code and
/// the error object.
///
/// A status a handler named explicitly on a successful reply is not known here:
/// the success status is the method's override, else the table's default.
pub fn call_status(
    table: &RouteTable,
    method: &MethodInfo,
    result: Result<(), &Error>,
) -> CallStatus {
    match result {
        Ok(()) => CallStatus {
            code: Code::Ok,
            http: success_status(table, method, None),
            close: close_code(table, method, 0),
            error: None,
        },
        Err(err) => {
            let mut err = err.clone();
            resolve_http(&mut err, table, Some(method));
            CallStatus {
                code: err.code,
                http: err.http,
                close: close_code(table, method, code_index(err.code)),
                error: Some(err),
            }
        }
    }
}

/// Sets the final HTTP status of a failure: the one named in code, then the
/// method's table, then the default. `method` is `None` for a failure that
/// arose before a method was chosen, to which no override applies.
pub(crate) fn resolve_http(err: &mut Error, table: &RouteTable, method: Option<&MethodInfo>) {
    let index = code_index(err.code);
    if err.names_http() {
        if (400..=599).contains(&err.http.as_u16()) {
            return;
        }
        tracing::warn!(
            status = err.http.as_u16(),
            code = err.code.as_str(),
            "ignoring a status set on a failed call outside 400-599"
        );
    }
    let default = default_table().http[index];
    let wanted = method
        .and_then(|m| status_table(table, m))
        .map_or(default, |t| t.http[index]);
    let wanted = if (400..=599).contains(&wanted) {
        wanted
    } else {
        default
    };
    err.http = StatusCode::from_u16(wanted).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
}

/// The success status: the handler's when it named one, else the method's
/// override, else the table's default.
pub(crate) fn success_status(
    table: &RouteTable,
    method: &MethodInfo,
    explicit: Option<StatusCode>,
) -> StatusCode {
    if let Some(status) = explicit {
        return status;
    }
    let wanted = if method.success != 0 {
        method.success
    } else {
        status_table(table, method).map_or(200, |t| t.http[0])
    };
    StatusCode::from_u16(wanted)
        .ok()
        .filter(|s| s.as_u16() >= 200)
        .unwrap_or(StatusCode::OK)
}

/// Adds `Grpc-Status` and `Grpc-Status-Name` unless the table turns them off.
pub(crate) fn stamp(table: &RouteTable, headers: &mut HeaderMap, code: Code) {
    if !table.status_headers() {
        return;
    }
    headers.insert(
        HeaderName::from_static("grpc-status"),
        HeaderValue::from((code as i32).unsigned_abs()),
    );
    headers.insert(
        HeaderName::from_static("grpc-status-name"),
        HeaderValue::from_static(code.as_str()),
    );
}

fn close_code(table: &RouteTable, method: &MethodInfo, index: usize) -> u16 {
    let wanted = status_table(table, method).map_or(0, |t| t.close[index]);
    if wanted != 0 {
        wanted
    } else {
        default_table().close[index]
    }
}

/// The table index of a code; one outside `1..=16` is `UNKNOWN`, so a failure
/// never indexes the success entry.
fn code_index(code: Code) -> usize {
    match code as i32 {
        n @ 1..=16 => n as usize,
        _ => Code::Unknown as usize,
    }
}

/// The method's table, or `None` when the route table has none (the defaults).
fn status_table(table: &RouteTable, method: &MethodInfo) -> Option<&'static StatusTable> {
    let tables = table.statuses();
    tables.get(usize::from(method.status)).or(tables.first())
}

/// The defaults of README 5.2 and 6.4.8.
fn default_table() -> StatusTable {
    let mut out = StatusTable {
        http: [0; CODES],
        close: [0; CODES],
    };
    for i in 0..CODES {
        out.http[i] = Code::from_i32(i as i32).http_status();
        out.close[i] = 4000 + i as u16;
    }
    out.close[0] = 1000;
    out
}

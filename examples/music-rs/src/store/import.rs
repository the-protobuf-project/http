//! The import of a release: staged track by track, stored all at once.

use super::{Catalog, FIXED_TIME};
use crate::model::Track;
use crate::requests::ImportTracksResponse;
use std::collections::BTreeMap;
use tonic::Status;

/// Nanoseconds in a second.
const SECOND: i128 = 1_000_000_000;

/// The tracks of one `ImportTracks` call, not yet in the catalog.
///
/// Nothing is visible until [`Catalog::commit`], which is what makes a stream
/// that fails half way leave no trace. It belongs to one call and takes no
/// lock.
#[derive(Debug)]
pub struct Import {
    /// The artist the tracks go under.
    parent: String,
    /// The staged tracks, by assigned resource name.
    tracks: BTreeMap<String, Track>,
    /// The running time so far, in nanoseconds.
    total: i128,
}

impl Import {
    /// Stages one track under the name the server has assigned it.
    ///
    /// # Errors
    ///
    /// `ALREADY_EXISTS` when the import already holds that name.
    pub fn add(&mut self, mut track: Track) -> Result<(), Status> {
        if self.tracks.contains_key(&track.name) {
            return Err(exists(&track.name));
        }
        if let Some(nanos) = parse_duration(&track.duration) {
            self.total += nanos;
            // Stored as protojson writes it, whatever spelling the client chose.
            track.duration = format_duration(nanos);
        }
        track.create_time = FIXED_TIME.to_string();
        self.tracks.insert(track.name.clone(), track);
        Ok(())
    }

    /// The response for the tracks staged so far.
    #[must_use]
    pub fn summary(&self) -> ImportTracksResponse {
        ImportTracksResponse {
            track_count: i32::try_from(self.tracks.len()).unwrap_or(i32::MAX),
            total_duration: format_duration(self.total),
        }
    }
}

impl Catalog {
    /// Starts an import under an artist.
    ///
    /// # Errors
    ///
    /// `NOT_FOUND` when the artist does not exist.
    pub fn new_import(&self, parent: &str) -> Result<Import, Status> {
        if !self.artist_exists(parent)? {
            return Err(no_artist(parent));
        }
        Ok(Import {
            parent: parent.to_string(),
            tracks: BTreeMap::new(),
            total: 0,
        })
    }

    /// Stores every staged track, or none.
    ///
    /// # Errors
    ///
    /// `ALREADY_EXISTS` when a name is taken, `NOT_FOUND` when the artist was
    /// deleted meanwhile.
    pub fn commit(&self, batch: Import) -> Result<(), Status> {
        let mut inner = self.lock()?;
        if !inner.artists.contains_key(&batch.parent) {
            return Err(no_artist(&batch.parent));
        }
        if let Some(name) = batch.tracks.keys().find(|n| inner.tracks.contains_key(*n)) {
            return Err(exists(name));
        }
        inner.tracks.extend(batch.tracks);
        Ok(())
    }
}

/// Reads a protojson `Duration` (`"1.5s"`) as nanoseconds, or `None` when it
/// is not one.
#[must_use]
pub fn parse_duration(text: &str) -> Option<i128> {
    let digits = |s: &str| s.bytes().all(|b| b.is_ascii_digit());
    let body = text.strip_suffix('s')?;
    let (sign, body) = body.strip_prefix('-').map_or((1, body), |rest| (-1, rest));
    let (whole, fraction) = body.split_once('.').unwrap_or((body, ""));
    if whole.is_empty()
        || whole.len() > 12
        || fraction.len() > 9
        || !digits(whole)
        || !digits(fraction)
    {
        return None;
    }
    let nanos: i128 = format!("{fraction:0<9}").parse().ok()?;
    Some(sign * (whole.parse::<i128>().ok()? * SECOND + nanos))
}

/// Writes nanoseconds, none negative, as protojson does: 0, 3, 6 or 9
/// fractional digits.
fn format_duration(total: i128) -> String {
    let (seconds, nanos) = (total / SECOND, total % SECOND);
    let fraction = format!("{nanos:09}");
    let fraction = match nanos {
        0 => "",
        n if n % 1_000_000 == 0 => &fraction[..3],
        n if n % 1_000 == 0 => &fraction[..6],
        _ => &fraction,
    };
    let point = if fraction.is_empty() { "" } else { "." };
    format!("{seconds}{point}{fraction}s")
}

fn exists(name: &str) -> Status {
    Status::already_exists(format!("Track {name:?} already exists."))
}

fn no_artist(name: &str) -> Status {
    Status::not_found(format!("Artist {name:?} not found."))
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;

    fn track(name: &str, duration: &str) -> Track {
        Track {
            name: format!("artists/miles/tracks/{name}"),
            duration: duration.into(),
            ..Default::default()
        }
    }

    #[test]
    fn durations_read_and_write_as_protojson_does() {
        for (text, nanos) in [
            ("0s", 0),
            ("545s", 545 * SECOND),
            ("1.5s", 1_500_000_000),
            ("0.000001s", 1_000),
            ("-1.5s", -1_500_000_000),
        ] {
            assert_eq!(parse_duration(text), Some(nanos), "{text}");
        }
        for text in ["", "s", "5", "1.0000000001s", "+1s", "1e3s", "--1s"] {
            assert_eq!(parse_duration(text), None, "{text}");
        }
        for (nanos, text) in [
            (0, "0s"),
            (4_300_000_000, "4.300s"),
            (1_000, "0.000001s"),
            (1, "0.000000001s"),
        ] {
            assert_eq!(format_duration(nanos), text);
        }
    }

    #[test]
    fn nothing_is_stored_until_the_commit() {
        let catalog = Catalog::seeded();
        let mut batch = catalog.new_import("artists/miles").unwrap();
        batch.add(track("nardis", "1.6s")).unwrap();
        batch.add(track("solar", "2.7s")).unwrap();
        assert!(catalog.get_track("artists/miles/tracks/nardis").is_err());
        assert_eq!(batch.summary().track_count, 2);
        assert_eq!(batch.summary().total_duration, "4.300s");
        catalog.commit(batch).unwrap();
        assert!(catalog.get_track("artists/miles/tracks/nardis").is_ok());
    }

    #[test]
    fn a_taken_name_stores_none_and_a_repeated_one_is_refused() {
        let catalog = Catalog::seeded();
        assert!(catalog.new_import("artists/nobody").is_err());
        let mut batch = catalog.new_import("artists/miles").unwrap();
        batch.add(track("nardis", "")).unwrap();
        assert!(batch.add(track("nardis", "")).is_err());
        batch.add(track("so-what", "")).unwrap();
        assert!(catalog.commit(batch).is_err());
        assert!(catalog.get_track("artists/miles/tracks/nardis").is_err());
    }
}

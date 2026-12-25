package music

// handler_import.go holds the client-streaming method, served over WebSocket
// only (README §6.4).

import (
	"errors"
	"io"

	"github.com/the-protobuf-project/transcode/examples/music-go/gen/music/v1"
	"github.com/the-protobuf-project/transcode/transcode-go"
	"github.com/the-protobuf-project/transcode/transcode-go/apierr"
)

// importTracks serves POST /v1/{parent=artists/*}/tracks:import with body: "*".
//
// It runs after the 101, so every failure here is the status frame that ends
// the call and never an HTTP status. What the URL alone can get wrong is checked
// before that, in [Service.BindUpgrade].
func (s *Service) importTracks(call *transcode.Call, conn *transcode.Duplex) error {
	parent, err := call.Capture("parent")
	if err != nil {
		return err
	}
	batch, err := s.catalog.NewImport(parent)
	if err != nil {
		return err
	}

	for {
		next, err := conn.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		message := &musicv1.ImportTracksRequest{}
		if err := decode(next, message); err != nil {
			return err
		}
		if violations := importViolations(message); len(violations) > 0 {
			return call.Invalid(violations...)
		}
		if err := batch.Add(message.Track); err != nil {
			return err
		}
	}

	// Encoded before the tracks are stored: a call that cannot answer must not
	// have changed anything.
	encoded, err := marshal.Marshal(batch.Summary())
	if err != nil {
		return encodeFailed(call)
	}
	if err := s.catalog.Commit(batch); err != nil {
		return err
	}
	return conn.Send(encoded)
}

// importViolations returns what is wrong with one message of the stream.
func importViolations(message *musicv1.ImportTracksRequest) []apierr.FieldViolation {
	var out []apierr.FieldViolation
	refuse := func(field, description, reason string) {
		out = append(out, apierr.FieldViolation{Field: field, Description: description, Reason: reason})
	}

	if message.Parent != "" {
		refuse("parent", "Bound by the URL, so a message must not set it.", "BOUND_BY_PATH")
	}
	track := message.GetTrack()
	if track.GetTitle() == "" {
		refuse("track.title", "Required.", "REQUIRED_FIELD")
	}
	if duration := track.GetDuration(); duration != nil && duration.AsDuration() <= 0 {
		refuse("track.duration", "Must be greater than zero.", "INVALID_VALUE")
	}
	if track.GetAvailability() == musicv1.Availability_AVAILABILITY_UNAVAILABLE {
		refuse("track.availability", "A withdrawn track cannot be imported.", "INVALID_VALUE")
	}
	return out
}

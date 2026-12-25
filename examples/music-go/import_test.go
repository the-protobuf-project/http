package music_test

// import_test.go covers the staging behind ImportTracks. What travels over the
// WebSocket is held to the Rust example by scripts/conformance.sh.

import (
	"testing"

	"github.com/the-protobuf-project/transcode/examples/music-go"
	"github.com/the-protobuf-project/transcode/examples/music-go/gen/music/v1"
	"google.golang.org/protobuf/types/known/durationpb"
)

func track(title string, seconds int64, nanos int32) *musicv1.Track {
	return &musicv1.Track{Title: title, Duration: &durationpb.Duration{Seconds: seconds, Nanos: nanos}}
}

func TestImportStoresNothingUntilCommit(t *testing.T) {
	catalog := music.SeededCatalog()
	batch, err := catalog.NewImport("artists/miles")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range []*musicv1.Track{track("Nardis", 1, 600_000_000), track("Solar", 2, 700_000_000), {Title: "Tune Up"}} {
		if err := batch.Add(tr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := catalog.GetTrack("artists/miles/tracks/nardis"); err == nil {
		t.Fatal("a staged track is visible before the commit")
	}
	got := batch.Summary()
	if got.TrackCount != 3 || got.TotalDuration.Seconds != 4 || got.TotalDuration.Nanos != 300_000_000 {
		t.Fatalf("summary = %v, want 3 tracks and 4.3s", got)
	}
	if err := catalog.Commit(batch); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.GetTrack("artists/miles/tracks/nardis"); err != nil {
		t.Fatal(err)
	}
}

func TestImportWithATakenNameStoresNone(t *testing.T) {
	catalog := music.SeededCatalog()
	batch, err := catalog.NewImport("artists/miles")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Nardis", "So What"} {
		if err := batch.Add(track(title, 1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := catalog.Commit(batch); err == nil {
		t.Fatal("a taken name was accepted")
	}
	if _, err := catalog.GetTrack("artists/miles/tracks/nardis"); err == nil {
		t.Fatal("a failed import stored a track")
	}
}

func TestImportRefusesAnUnknownArtistAndARepeatedName(t *testing.T) {
	catalog := music.SeededCatalog()
	if _, err := catalog.NewImport("artists/nobody"); err == nil {
		t.Fatal("an unknown artist was accepted")
	}
	batch, err := catalog.NewImport("artists/miles")
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Add(track("Nardis", 1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := batch.Add(track("nardis", 1, 0)); err == nil {
		t.Fatal("a repeated name was accepted")
	}
}

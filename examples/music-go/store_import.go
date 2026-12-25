package music

// store_import.go holds the import of a release: staged track by track, stored
// all at once.

import (
	"github.com/the-protobuf-project/transcode/examples/music-go/gen/music/v1"
	"google.golang.org/protobuf/types/known/durationpb"
)

// Import is the tracks of one ImportTracks call, not yet in the catalog.
//
// Nothing is visible until [Catalog.Commit], which is what makes a stream that
// fails half way leave no trace. It belongs to one call and takes no lock.
type Import struct {
	// parent is the artist the tracks go under.
	parent string

	// tracks is keyed by assigned resource name.
	tracks map[string]*musicv1.Track

	// total is the running time so far.
	total durationpb.Duration
}

// NewImport starts an import under an artist, which must exist.
func (c *Catalog) NewImport(parent string) (*Import, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.artists[parent]; !ok {
		return nil, notFound("Artist", parent)
	}
	return &Import{parent: parent, tracks: map[string]*musicv1.Track{}}, nil
}

// Add stages one track under the name the server assigns it.
func (i *Import) Add(track *musicv1.Track) error {
	track.Name = i.parent + "/tracks/" + slug(track.Title)
	if _, repeated := i.tracks[track.Name]; repeated {
		return alreadyExists("Track", track.Name)
	}
	track.CreateTime = FixedTime()
	i.tracks[track.Name] = track

	// Summed as seconds and nanoseconds: a time.Duration holds 292 years, which
	// is far less than the durations the message can carry.
	const second = 1_000_000_000
	nanos := int64(i.total.Nanos) + int64(track.GetDuration().GetNanos())
	i.total.Seconds += track.GetDuration().GetSeconds() + nanos/second
	i.total.Nanos = int32(nanos % second)
	return nil
}

// Summary is the response for the tracks staged so far.
func (i *Import) Summary() *musicv1.ImportTracksResponse {
	return &musicv1.ImportTracksResponse{
		TrackCount:    int32(len(i.tracks)),
		TotalDuration: &durationpb.Duration{Seconds: i.total.Seconds, Nanos: i.total.Nanos},
	}
}

// Commit stores every staged track, or none when a name is taken or the artist
// was deleted meanwhile.
func (c *Catalog) Commit(batch *Import) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.artists[batch.parent]; !ok {
		return notFound("Artist", batch.parent)
	}
	for _, name := range sortedNames(batch.tracks) {
		if _, taken := c.tracks[name]; taken {
			return alreadyExists("Track", name)
		}
	}
	for name, track := range batch.tracks {
		c.tracks[name] = track
	}
	return nil
}

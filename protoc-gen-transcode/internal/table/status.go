package table

import (
	"strconv"
	"strings"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// Numbers renders values as a comma list, "200, 499, ...", the same in both
// languages.
func Numbers(values []uint16) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.Itoa(int(v))
	}
	return strings.Join(parts, ", ")
}

// Statuses returns the status tables of a route table and whether the status
// headers are on. A model that carries no tables gets the defaults of README
// 5.2 and 6.4.8, with the headers on, so both targets render the same.
func Statuses(m *model.Model) ([]model.StatusTable, bool) {
	if len(m.Statuses) == 0 {
		return model.DefaultStatuses(), true
	}
	return m.Statuses, m.StatusHeaders
}

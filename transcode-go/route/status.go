package route

// status.go is the status mapping a generated table carries (README 5.2, 5.5,
// 6.4.8). The runtime reads these numbers and never http.yaml.

// Codes is the number of gRPC status codes: OK (0) and the 16 error codes.
const Codes = 17

// StatusTable is the effective mapping of one set of methods, indexed by gRPC
// code number 0..16.
type StatusTable struct {
	// HTTP is the HTTP status of each code (README 5.2). HTTP[0] is the
	// default success status.
	HTTP [Codes]uint16

	// Close is the WebSocket close code of each code (README 6.4.8). Close[0]
	// is 1000.
	Close [Codes]uint16
}

// WithStatus sets the status tables of the route table and whether the gRPC
// status headers are on (README 5.2), and returns the table.
//
// Zero-value rule: a table without status tables means the defaults of README
// 5.2 and 6.4.8, and the status headers are on. No behaviour reads them yet.
func (t *Table) WithStatus(tables []StatusTable, headers bool) *Table {
	t.statuses = tables
	t.noStatusHeaders = !headers
	return t
}

// Statuses returns the status tables, entry 0 first; empty means the defaults.
func (t *Table) Statuses() []StatusTable { return t.statuses }

// StatusHeaders reports whether the gRPC status headers are on (README 5.2).
func (t *Table) StatusHeaders() bool { return !t.noStatusHeaders }

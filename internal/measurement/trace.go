package measurement

import (
	"errors"
	"strconv"
	"time"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/workflow"
)

// Trace writes a single OTLP/JSON ExportTraceServiceRequest for offline
// ingestion. Deliberately exclude source, free-form text and tool output.
func Trace(w *workflow.Snapshot, path string) (string, error) {
	if !w.State.Stopped() || len(w.Events) == 0 {
		return "", errors.New("only completed runs have final traces")
	}
	hash := func(s string) string { return artifact.Digest([]byte(s)) }
	traceID := hash(w.ID + w.Created.String() + w.Source)[:32]
	root := hash(traceID)[:16]
	type fields = map[string]any
	attr := func(k, v string) fields { return fields{"key": k, "value": fields{"stringValue": v}} }
	stamp := func(t time.Time) string { return strconv.FormatInt(t.UnixNano(), 10) }
	var spans []fields
	add := func(id, parent, name string, from, to time.Time, failed bool, tags ...fields) {
		status := 1
		if failed {
			status = 2
		}
		span := fields{"traceId": traceID, "spanId": id, "name": name, "kind": 1, "startTimeUnixNano": stamp(from), "endTimeUnixNano": stamp(to), "attributes": tags, "status": fields{"code": status}}
		if parent != "" {
			span["parentSpanId"] = parent
		}
		spans = append(spans, span)
	}
	last := w.Events[len(w.Events)-1].At
	add(root, "", "sdlc.workflow", w.Created, last, w.State != workflow.AwaitingApproval, attr("sdlc.state", string(w.State)), attr("sdlc.attempts", strconv.Itoa(w.Attempts)))
	var active workflow.Event
	for _, e := range w.Events {
		if e.Kind == "start" {
			active = e
			continue
		}
		if active.Effect == "" {
			continue
		}
		failed := e.Kind != "finish" || e.Agent != nil && e.Agent.Failure != ""
		for _, check := range e.Checks {
			failed = failed || check.Status != "passed"
		}
		if e.Independent != nil {
			for _, obs := range e.Independent.Results {
				failed = failed || !obs.Passed
			}
		}
		add(hash(traceID + active.Effect)[:16], root, "sdlc.operation", active.At, e.At, failed, attr("sdlc.effect", active.Effect))
		active = workflow.Event{}
	}
	resource := fields{"attributes": []fields{attr("service.name", "sdlc")}}
	scope := fields{"scope": fields{"name": "github.com/pmenglund/sdlc"}, "spans": spans}
	return artifact.Write(path, fields{"resourceSpans": []fields{{"resource": resource, "scopeSpans": []fields{scope}}}})
}

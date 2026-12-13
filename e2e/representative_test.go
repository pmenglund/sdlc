//go:build linux && trials

package e2e_test

import (
	"encoding/json/v2"
	"go/format"
	"os"
	"testing"
)

// Distinct downstream changes. Test inputs and expected answers live only
// on the coordinator, separate from the intent and editable function.
type example struct{ input, expected string }

func representative() []scenario {
	return []scenario{
		{name: "deduplicate", intent: "Normalize comma-separated ASCII customer IDs. Trim surrounding spaces, uppercase, discard empty items, de-duplicate after normalization and keep the first occurrence. Join with commas.",
			solution: `package main
import "strings"
func transform(s string) string {
 seen:=map[string]bool{}
 var out []string
 for _,part:=range strings.Split(s,","){
  id:=strings.ToUpper(strings.TrimSpace(part))
  if id!="" && !seen[id]{seen[id]=true;out=append(out,id)}
 }
 return strings.Join(out,",")
}`, examples: []example{{" bob,ALICE,Bob, ,eve", "BOB,ALICE,EVE"}, {",,", ""}, {"x,x,y,x", "X,Y"}, {"A,B", "A,B"}}},
		{name: "utc-date", intent: "Convert an RFC3339 timestamp to its UTC calendar date in YYYY-MM-DD form. Return invalid for malformed input.",
			solution: `package main
import "time"
func transform(s string) string{
 v,err:=time.Parse(time.RFC3339,s)
 if err!=nil{return "invalid"}
 return v.UTC().Format("2006-01-02")
}`, examples: []example{{"2024-03-01T00:15:00+02:00", "2024-02-29"}, {"2025-12-31T23:45:00-03:00", "2026-01-01"}, {"2025-02-29T00:00:00Z", "invalid"}, {"2026-05-04T13:10:08Z", "2026-05-04"}}},
		{name: "csv-column", intent: "Parse one CSV record using Go encoding/csv. Return the second field exactly, including embedded commas, quotes and empty values. Return invalid for malformed records or fewer than two fields.",
			solution: `package main
import ("strings"; "encoding/csv")
func transform(s string) string{
 fields,err:=csv.NewReader(strings.NewReader(s)).Read()
 if err!=nil||len(fields)<2{return "invalid"}
 return fields[1]
}`, examples: []example{{`x,"a,b",9`, "a,b"}, {`x,"say ""hi"""`, `say "hi"`}, {"only", "invalid"}, {"x,,y", ""}, {`x,"broken`, "invalid"}}},
	}
}

const inputFunc = `package main

func transform(s string) string { return s }
`

func (tc scenario) proposed(t *testing.T) string {
	if len(tc.examples) == 0 {
		return calc(tc.solution)
	}
	src, err := format.Source([]byte(tc.solution))
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func (tc scenario) specification(t *testing.T) string {
	type fields = map[string]any
	var cases []fields
	for n, ex := range tc.examples {
		cases = append(cases, fields{"id": "case-" + string(rune('a'+n)), "args": []string{ex.input}, "baseline_stdout": ex.input + "\n", "stdout": ex.expected + "\n"})
	}
	data, err := json.Marshal(fields{"version": 1, "requirements": []fields{{"id": tc.name, "risk": "R1", "source": "intent.md", "description": tc.intent, "cases": cases}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRepresentativeTrials(t *testing.T) {
	runTrials(t, trialWorker{model: "synthetic", price: "5", hourly: "2", image: os.Getenv("SDLC_TRIAL_IMAGE")}, representative())
}

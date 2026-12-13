package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/governance"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/verification"
)

type gateFlags struct {
	number                                   int
	upload                                   bool
	gate                                     governance.Gate
	role, key, confirm, checks               string
	rules                                    string
	enabled                                  bool
	spec, suite, digest, base, revision, out string
}

func (g *gateFlags) register(fs *flag.FlagSet) {
	switch name := fs.Name(); name {
	case "evidence", "accept", "endorse", "merge", "report", "benchmark", "pr-open", "pr-status", "pr-merge":
		gate := &g.gate
		fs.StringVar(&gate.PolicyPath, "policy", "", "external trusted policy")
		fs.StringVar(&gate.Pin, "pin", "", "externally approved policy SHA-256")
		fs.StringVar(&gate.Revision, "revision", "", "exact commit ID")
		if name != "endorse" {
			if name != "pr-status" {
				fs.StringVar(&gate.Suite, "suite", "", "external suite")
			}
			fs.StringVar(&gate.Base, "base", "", "original full commit ID")
		}
		if name == "pr-open" || name == "pr-merge" {
			fs.StringVar(&g.confirm, "confirm", "", "confirm the exact approved commit ID")
		}
		if name == "pr-merge" || name == "pr-status" {
			fs.IntVar(&g.number, "number", 0, "GitHub pull request number")
		}
		if name == "pr-open" {
			fs.BoolVar(&g.upload, "upload", false, "upload the reviewed commit to a new branch if absent")
		}
		if name == "pr-open" || name == "pr-status" {
			break
		}
		if name != "evidence" {
			fs.StringVar(&gate.Evidence, "evidence", "", "external evidence artifact")
		}
		if name == "evidence" || name == "endorse" {
			fs.StringVar(&g.out, "out", "", "new external artifact")
		} else {
			fs.Int64Var(&gate.RunID, "run-id", 0, "protected GitHub Actions push run ID when required")
			fs.Func("signature", "external signed decision, repeat for each role", func(s string) error {
				if len(gate.Signatures) >= 4 {
					return errors.New("at most four signatures")
				}
				gate.Signatures = append(gate.Signatures, s)
				return nil
			})
		}
		if name == "endorse" {
			fs.StringVar(&g.role, "role", "", "ci, reviewer, adversarial or human")
			fs.StringVar(&g.key, "key", "", "private Ed25519 seed file")
			fs.StringVar(&g.confirm, "confirm", "", "reviewed evidence SHA-256")
			fs.StringVar(&g.checks, "passed-checks", "", "protected CI issuer only, comma-separated mandatory check names")
		}
	case "architecture":
		fs.StringVar(&g.rules, "rules", "", "external architecture rules")
	case "risk":
		g.revisions(fs)
	case "generate":
		fs.StringVar(&g.spec, "spec", "", "external specification file")
		fs.StringVar(&g.out, "out", "", "new external suite file")
	case "check":
		fs.StringVar(&g.out, "out", "", "optional new external evidence file")
		fs.StringVar(&g.suite, "suite", "", "external verification suite")
		fs.StringVar(&g.digest, "digest", "", "approved suite SHA-256")
		g.revisions(fs)
	default:
		return
	}
	g.enabled = fs.Name() != "report" && fs.Name() != "benchmark"
}

func (g *gateFlags) revisions(fs *flag.FlagSet) {
	fs.StringVar(&g.base, "base", "", "full original commit ID")
	fs.StringVar(&g.revision, "revision", "", "full candidate HEAD commit ID")
}

func (g gateFlags) execute(ctx context.Context, r *report) int {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var err error
	switch r.Command {
	case "pr-open", "pr-status", "pr-merge":
		r.Pull, err = g.gate.Pull(ctx, r.Command, g.number, g.confirm, g.upload)
		if err == nil {
			r.Message = fmt.Sprintf("%s  CI %s  run %d", r.Pull.URL, r.Pull.CI, r.Pull.RunID)
			if r.Pull.Merged != "" {
				r.Message = "Merged " + r.Pull.URL + " at " + r.Pull.Merged
			}
			if r.Pull.CI == "pending" {
				r.Status = "pending"
				return pending
			}
			if r.Pull.CI == "failed" {
				r.Status = verification.Failed
				return violation
			}
		}
	case "evidence", "accept", "merge":
		var stmt *governance.Statement
		if r.Command == "evidence" {
			stmt, r.Digest, err = g.gate.Record(ctx, g.out)
			r.Message = "Recorded unsigned evidence " + r.Digest
		} else {
			stmt, err = g.gate.Decide(ctx, r.Command == "merge")
			r.Message = "Accepted " + g.gate.Revision
			if r.Command == "merge" {
				r.Message = "Advanced protected branch to " + g.gate.Revision
			}
		}
		if err == nil {
			r.Evidence = stmt.Proof
			r.Risk = stmt.Risk
			r.Changes = stmt.Changes
		}
	case "endorse":
		r.Digest, err = g.gate.Endorse(g.role, g.key, g.confirm, g.checks, g.out)
		r.Message = "Signed " + g.role + " decision " + r.Digest
	case "architecture":
		var rules governance.Architecture
		if _, err = artifact.Load(g.rules, &rules); err == nil {
			err = rules.Check(ctx, ".")
		}
		r.Message = "Architecture checks passed"
	case "risk":
		r.Risk, r.Changes, err = governance.Risk(ctx, ".", g.base, g.revision, nil)
		r.Message = fmt.Sprintf("%s across %d changed files", r.Risk, len(r.Changes))
	case "generate":
		r.Digest, err = proof.Generate(g.spec, g.out)
		if err != nil {
			r.Message = err.Error()
			return invalid
		}
		r.Message = "Generated suite " + r.Digest
	case "check":
		r.Evidence, err = proof.Check(ctx, ".", g.base, g.revision, g.suite, g.digest)
		if err == nil {
			if g.out != "" {
				r.Digest, err = artifact.Write(g.out, r.Evidence)
			}
			r.Message = fmt.Sprintf("Verified %d/%d requirements at %s", r.Evidence.Verified, r.Evidence.Total, g.revision)
		}
	}
	if err != nil {
		r.Message = err.Error()
		if errors.Is(ctx.Err(), context.Canceled) {
			r.Status = verification.Cancelled
			return cancelled
		}
		if errors.Is(err, proof.ErrViolation) {
			r.Status = verification.Failed
			return violation
		}
		r.Status = "blocked"
		return execution
	}
	r.Status = verification.Passed
	return ok
}

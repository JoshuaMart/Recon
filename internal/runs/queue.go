package runs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// EnqueueRecon queues a recon on a wildcard. queued is false, with a reason,
// when the wildcard cannot be scanned or already has a run queued or running.
func EnqueueRecon(ctx context.Context, q *sqlcgen.Queries, wildcardID uuid.UUID, trigger string, now time.Time) (run sqlcgen.Run, queued bool, reason string, err error) {
	w, err := q.GetWildcard(ctx, wildcardID)
	if err != nil {
		return sqlcgen.Run{}, false, "", err
	}
	p, err := q.GetProgram(ctx, w.ProgramID)
	if err != nil {
		return sqlcgen.Run{}, false, "", err
	}
	switch {
	case !w.RuleInForce:
		return sqlcgen.Run{}, false, "the wildcard's rule is closed", nil
	case p.State != "active":
		return sqlcgen.Run{}, false, "the program is " + p.State, nil
	}
	r, err := q.EnqueueRun(ctx, sqlcgen.EnqueueRunParams{
		ProgramID: w.ProgramID, Kind: "recon", Stage: "full", WildcardID: &w.ID, Trigger: trigger, Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlcgen.Run{}, false, "a recon is already queued or running on this wildcard", nil
	}
	if err != nil {
		return sqlcgen.Run{}, false, "", err
	}
	return r, true, "", nil
}

// dueHosts is how one kind of run is cut from the hosts' due dates. The CT
// lane and the rest of the inventory have their own queries, so that a host is
// only ever on one side.
type dueHosts struct {
	kind    string
	program func(context.Context, sqlcgen.NextDueProgramParams) (uuid.UUID, error)
	full    func(context.Context, sqlcgen.DueFullParams) ([]string, error)
	resolve func(context.Context, sqlcgen.DueFullParams) ([]string, error)
	enqueue func(context.Context, sqlcgen.EnqueueVerificationParams) (sqlcgen.Run, error)
	// resolveFirst says when the resolves due go before the fulls due. Nil is
	// never: in the CT lane a full is what finds something, within minutes.
	resolveFirst func(context.Context, sqlcgen.ResolveFirstParams) (bool, error)
}

func verificationHosts(q *sqlcgen.Queries) dueHosts {
	return dueHosts{
		kind:    kindVerification,
		program: q.NextDueProgram,
		full:    q.DueFull,
		resolve: func(ctx context.Context, p sqlcgen.DueFullParams) ([]string, error) {
			return q.DueResolve(ctx, sqlcgen.DueResolveParams(p))
		},
		enqueue:      q.EnqueueVerification,
		resolveFirst: q.ResolveFirst,
	}
}

func candidateHosts(q *sqlcgen.Queries) dueHosts {
	return dueHosts{
		kind: kindCandidate,
		program: func(ctx context.Context, p sqlcgen.NextDueProgramParams) (uuid.UUID, error) {
			return q.NextDueCTProgram(ctx, sqlcgen.NextDueCTProgramParams(p))
		},
		full: func(ctx context.Context, p sqlcgen.DueFullParams) ([]string, error) {
			return q.DueFullCT(ctx, sqlcgen.DueFullCTParams(p))
		},
		resolve: func(ctx context.Context, p sqlcgen.DueFullParams) ([]string, error) {
			return q.DueResolveCT(ctx, sqlcgen.DueResolveCTParams(p))
		},
		enqueue: func(ctx context.Context, p sqlcgen.EnqueueVerificationParams) (sqlcgen.Run, error) {
			return q.EnqueueCandidate(ctx, sqlcgen.EnqueueCandidateParams(p))
		},
	}
}

// next is the stage whose oldest host has waited longest, and its hosts. With
// the fulls always first, a backlog of candidates hardly moved: each batch that
// answered brought fulls due over the next minutes, and one of them was enough
// to hold the next batch.
func (h dueHosts) next(ctx context.Context, due sqlcgen.DueFullParams) (stage string, targets []string, err error) {
	if h.resolveFirst != nil {
		first, err := h.resolveFirst(ctx, sqlcgen.ResolveFirstParams{ProgramID: due.ProgramID, Now: due.Now})
		if err != nil {
			return "", nil, err
		}
		if first {
			targets, err = h.resolve(ctx, due)
			return "resolve", targets, err
		}
	}
	if targets, err = h.full(ctx, due); err != nil || len(targets) > 0 {
		return "full", targets, err
	}
	targets, err = h.resolve(ctx, due)
	return "resolve", targets, err
}

// enqueueDue queues one run over the due hosts of the program holding the
// oldest due date. One run of each kind is queued or running at a time.
func (s *Scheduler) enqueueDue(ctx context.Context, hosts dueHosts) error {
	now := s.now()
	waiting, err := s.Store.Q.WaitingPrograms(ctx, sqlcgen.WaitingProgramsParams{Kind: hosts.kind, Now: now})
	if err != nil {
		return err
	}
	programID, err := hosts.program(ctx, sqlcgen.NextDueProgramParams{Now: now, Waiting: waiting})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	due := sqlcgen.DueFullParams{ProgramID: programID, Now: now, Lim: int32(s.Batch)} //nolint:gosec // validated by the config
	stage, targets, err := hosts.next(ctx, due)
	if err != nil || len(targets) == 0 {
		return err
	}
	_, err = hosts.enqueue(ctx, sqlcgen.EnqueueVerificationParams{
		ProgramID: programID, Stage: stage, Targets: targets, Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // one is already queued or running
	}
	return err
}

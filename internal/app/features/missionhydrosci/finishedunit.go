// internal/app/features/missionhydrosci/finishedunit.go
package missionhydrosci

import (
	"context"
	"time"

	"github.com/dalemusser/stratahub/internal/domain/models"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

// The game reports a unit complete (POST /api/progress/complete) only after
// the unit's ending has played. A student who leaves between the last quest
// and that report is still on the unit here, and the game's save brings them
// back to a finished unit with nothing to do, or to playing it again. The
// game logs the last quest's success when it happens, so a page load that
// finds it completes the unit then.

// unitLastQuestKeys maps a unit to the log eventKey of its last quest's
// finish event: What Was That?, Claim of Command, Leader of Evidence, Chief
// of Reasoning. The game finishes a quest only by success. The last unit is
// not listed: the game's end is its own report (HandleEndGame).
var unitLastQuestKeys = map[string]string{
	"unit1": "questFinishEvent:34",
	"unit2": "questFinishEvent:54",
	"unit3": "questFinishEvent:55",
	"unit4": "questFinishEvent:56",
}

const (
	// finishedUnitTimeout bounds the log lookup: the page must not wait long
	// for it, and the next page load looks again.
	finishedUnitTimeout = 3 * time.Second
	// finishedUnitClockSlack is how far a device clock may run behind ours.
	finishedUnitClockSlack = 5 * time.Minute
)

// completeFinishedUnit completes the member's current unit when the log shows
// its last quest finished since the member was put on the unit, and returns
// the progress to use (unchanged when there is nothing to do or the lookup
// fails). progress.UpdatedAt is when the member was put on the unit, so a
// staff member who sets a student back to a finished unit is respected: only
// a finish after that counts.
func (h *Handler) completeFinishedUnit(ctx context.Context, wsID, userID primitive.ObjectID, progress models.MHSUserProgress, manifest ContentManifest) models.MHSUserProgress {
	key := unitLastQuestKeys[progress.CurrentUnit]
	if key == "" || h.Logs == nil {
		return progress
	}
	// Only when the collection has a unit to go on to.
	hasNext := false
	for i, u := range manifest.Units {
		if u.ID == progress.CurrentUnit {
			hasNext = i+1 < len(manifest.Units)
			break
		}
	}
	if !hasNext {
		return progress
	}

	lookupCtx, cancel := context.WithTimeout(ctx, finishedUnitTimeout)
	defer cancel()
	finished, err := h.Logs.HasEventSince(lookupCtx, mhsGameID, userID.Hex(), key, progress.UpdatedAt, finishedUnitClockSlack)
	if err != nil {
		h.Log.Warn("finished-unit check failed", zap.String("user_id", userID.Hex()), zap.String("unit", progress.CurrentUnit), zap.Error(err))
		return progress
	}
	if !finished {
		return progress
	}
	updated, err := h.ProgressStore.CompleteUnit(ctx, wsID, userID, progress.CurrentUnit, len(manifest.Units))
	if err != nil {
		h.Log.Error("failed to complete a finished unit", zap.String("user_id", userID.Hex()), zap.String("unit", progress.CurrentUnit), zap.Error(err))
		return progress
	}
	h.Log.Info("completed a finished MHS unit the game had not reported",
		zap.String("workspace_id", wsID.Hex()),
		zap.String("user_id", userID.Hex()),
		zap.String("unit", progress.CurrentUnit),
		zap.String("now_on", updated.CurrentUnit),
	)
	return updated
}

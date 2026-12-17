// internal/app/features/missionhydrosci/units.go
package missionhydrosci

import (
	"net/http"

	"github.com/dalemusser/stratahub/internal/app/system/auth"
	"github.com/dalemusser/stratahub/internal/app/system/format"
	"github.com/dalemusser/stratahub/internal/app/system/viewdata"
	"github.com/dalemusser/stratahub/internal/app/system/workspace"
	"github.com/dalemusser/waffle/pantry/templates"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ServeUnits renders the single-launch unit page with progress tracking.
func (h *Handler) ServeUnits(w http.ResponseWriter, r *http.Request) {
	manifest, _, collInfo := h.resolveManifestAndInfo(r)

	// Load user progress
	var currentUnit string
	var completedUnits []string
	var isComplete, gameEnded bool
	wsID := workspace.IDFromRequest(r)

	if user, ok := auth.CurrentUser(r); ok {
		userID, err := primitive.ObjectIDFromHex(user.ID)
		if err != nil {
			h.ErrLog.LogServerError(w, r, "invalid user id on MHS units page", err, "Something went wrong loading Mission HydroSci.", "/dashboard")
			return
		}
		// GetOrCreate returns a record on success (defaulting a new user to
		// unit1). A non-nil error is a real DB failure — surface it rather than
		// rendering the page as a brand-new user on unit1, which would show a
		// mid-course student the wrong current unit and could gate them out of
		// their real one.
		progress, err := h.ProgressStore.GetOrCreate(r.Context(), wsID, userID)
		if err != nil {
			h.ErrLog.LogServerError(w, r, "load MHS progress failed", err, "Couldn't load your Mission HydroSci progress. Please try again.", "/dashboard")
			return
		}
		if user.Role == "member" {
			progress = h.completeFinishedUnit(r.Context(), wsID, userID, progress, manifest)
		}
		currentUnit = progress.CurrentUnit
		completedUnits = progress.CompletedUnits
		isComplete = progress.CurrentUnit == "complete"
		gameEnded = progress.GameEnded()
	}
	if currentUnit == "" {
		currentUnit = "unit1"
	}

	// Build completed set for quick lookup
	completedSet := make(map[string]bool, len(completedUnits))
	for _, u := range completedUnits {
		completedSet[u] = true
	}

	units := make([]UnitVM, len(manifest.Units))
	for i, u := range manifest.Units {
		var status string
		switch {
		case completedSet[u.ID]:
			status = "completed"
		case u.ID == currentUnit:
			status = "current"
		default:
			status = "future"
		}

		units[i] = UnitVM{
			ID:              u.ID,
			Title:           u.Title,
			Version:         u.Version,
			BuildIdentifier: u.BuildIdentifier,
			TotalSize:       u.TotalSize,
			SizeLabel:       format.Bytes(u.TotalSize),
			Status:          status,
		}
	}

	// Compute next unit ID
	var nextUnitID string
	if !isComplete {
		for i, u := range manifest.Units {
			if u.ID == currentUnit && i+1 < len(manifest.Units) {
				nextUnitID = manifest.Units[i+1].ID
				break
			}
		}
	}

	// collInfo (resolved with the manifest above) feeds the read-only version line.

	// The ceremony row: members open it once the game has ended (the
	// end-of-game mark, not unit completion), staff any time.
	var ceremonyCard *CeremonyCardVM
	if manifest.Ceremony != nil {
		isMember := true
		if user, ok := auth.CurrentUser(r); ok {
			isMember = user.Role == "member"
		}
		card := &CeremonyCardVM{
			Version:   manifest.Ceremony.Version,
			SizeLabel: format.Bytes(manifest.Ceremony.TotalSize),
			URL:       CeremonyPath,
		}
		switch {
		case !isMember:
			card.Label, card.CanOpen = "Open (preview)", true
		case gameEnded:
			card.Label, card.CanOpen = "Watch", true
		default:
			card.Label = "After the game ends"
			if n := len(manifest.Units); n > 0 {
				card.Label = "After " + manifest.Units[n-1].Title
			}
		}
		ceremonyCard = card
	}

	data := UnitsData{
		BaseVM:               viewdata.LoadBase(r, h.DB),
		Units:                units,
		CurrentUnit:          currentUnit,
		IsComplete:           isComplete,
		GameEnded:            gameEnded,
		CeremonyURL:          ceremonyURLFor(manifest),
		Ceremony:             ceremonyCard,
		NextUnitID:           nextUnitID,
		CollectionOverride:   collInfo.IsOverride,
		ActiveCollectionName: collInfo.Name,
	}
	data.Title = "Mission HydroSci"

	templates.Render(w, r, "missionhydrosci_units", data)
}

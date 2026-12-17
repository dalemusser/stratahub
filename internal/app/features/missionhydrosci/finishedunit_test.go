package missionhydrosci

import (
	"testing"
	"time"

	"github.com/dalemusser/stratahub/internal/app/store/logdata"
	"github.com/dalemusser/stratahub/internal/app/store/mhsuserprogress"
	"github.com/dalemusser/stratahub/internal/testutil"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

func TestCompleteFinishedUnit(t *testing.T) {
	db := testutil.SetupTestDB(t)
	ctx, cancel := testutil.TestContext()
	defer cancel()
	h := &Handler{Log: zap.NewNop(), ProgressStore: mhsuserprogress.New(db), Logs: logdata.New(db)}
	five := ContentManifest{Units: []ContentManifestUnit{{ID: "unit1"}, {ID: "unit2"}, {ID: "unit3"}, {ID: "unit4"}, {ID: "unit5"}}}
	ws := primitive.NewObjectID()
	const gameTime = "2006-01-02T15:04:05.0000000Z"

	// Each case: the student is put on the unit, then the log receives one
	// event arriving "arrived" after that and carrying the device time "device".
	cases := []struct {
		name, unit, key string
		arrived, device time.Duration
		other           bool // the event belongs to another student
		manifest        ContentManifest
		want            string
	}{
		{"unit 1 finished", "unit1", "questFinishEvent:34", time.Minute, time.Minute, false, five, "unit2"},
		{"unit 2 finished", "unit2", "questFinishEvent:54", time.Minute, time.Minute, false, five, "unit3"},
		{"unit 3 finished", "unit3", "questFinishEvent:55", time.Minute, time.Minute, false, five, "unit4"},
		{"unit 4 finished", "unit4", "questFinishEvent:56", time.Minute, time.Minute, false, five, "unit5"},
		{"device clock a little behind", "unit1", "questFinishEvent:34", time.Minute, -2 * time.Minute, false, five, "unit2"},
		{"finished before staff set the student back", "unit1", "questFinishEvent:34", -time.Hour, -time.Hour, false, five, "unit1"},
		{"old finish sent again after the set-back", "unit1", "questFinishEvent:34", time.Minute, -24 * time.Hour, false, five, "unit1"},
		{"another quest of the unit", "unit1", "questFinishEvent:30", time.Minute, time.Minute, false, five, "unit1"},
		{"another unit's last quest", "unit2", "questFinishEvent:34", time.Minute, time.Minute, false, five, "unit2"},
		{"another student's finish", "unit1", "questFinishEvent:34", time.Minute, time.Minute, true, five, "unit1"},
		{"last unit: the game's own end", "unit5", "questFinishEvent:56", time.Minute, time.Minute, false, five, "unit5"},
		{"no unit to go on to", "unit1", "questFinishEvent:34", time.Minute, time.Minute, false, ContentManifest{Units: five.Units[:1]}, "unit1"},
		{"collection did not resolve", "unit1", "questFinishEvent:34", time.Minute, time.Minute, false, ContentManifest{}, "unit1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			user := primitive.NewObjectID()
			if _, err := h.ProgressStore.GetOrCreate(ctx, ws, user); err != nil {
				t.Fatal(err)
			}
			if err := h.ProgressStore.SetToUnit(ctx, ws, user, c.unit); err != nil {
				t.Fatal(err)
			}
			p, err := h.ProgressStore.GetOrCreate(ctx, ws, user)
			if err != nil {
				t.Fatal(err)
			}
			owner := user
			if c.other {
				owner = primitive.NewObjectID()
			}
			at := p.UpdatedAt.Add(c.arrived)
			if _, err := db.Collection("logdata").InsertOne(ctx, bson.M{
				"_id": primitive.NewObjectIDFromTimestamp(at), "game": "mhs", "user_id": owner.Hex(), "eventType": "questEvent",
				"eventKey": c.key, "serverTimestamp": at, "timestamp": p.UpdatedAt.Add(c.device).Format(gameTime),
			}); err != nil {
				t.Fatal(err)
			}
			if got := h.completeFinishedUnit(ctx, ws, user, p, c.manifest); got.CurrentUnit != c.want {
				t.Errorf("returned current unit %s, want %s", got.CurrentUnit, c.want)
			}
			if stored, _ := h.ProgressStore.GetOrCreate(ctx, ws, user); stored.CurrentUnit != c.want {
				t.Errorf("stored current unit %s, want %s", stored.CurrentUnit, c.want)
			}
		})
	}

	t.Run("log database not configured", func(t *testing.T) {
		user := primitive.NewObjectID()
		p, _ := h.ProgressStore.GetOrCreate(ctx, ws, user)
		noLogs := &Handler{Log: zap.NewNop(), ProgressStore: h.ProgressStore}
		if got := noLogs.completeFinishedUnit(ctx, ws, user, p, five); got.CurrentUnit != "unit1" {
			t.Errorf("current unit %s, want unit1", got.CurrentUnit)
		}
	})
}

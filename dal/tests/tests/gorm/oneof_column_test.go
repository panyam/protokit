package gorm

import (
	"testing"

	wwv1 "github.com/panyam/protokit/dal/tests/gen/go/weewar/v1"
	"github.com/panyam/protokit/dal/tests/gen/gorm/gorm"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// moves sets each kind of move_type member, an empty message among them, and none.
func moves() []*wwv1.GameMove {
	return []*wwv1.GameMove{
		{Player: 1, MoveType: &wwv1.GameMove_MoveUnit{MoveUnit: &wwv1.MoveUnitAction{FromQ: 1, FromR: 2, ToQ: 3, ToR: 4}}},
		{Player: 2, MoveType: &wwv1.GameMove_AttackUnit{AttackUnit: &wwv1.AttackUnitAction{AttackerQ: 5, DefenderR: -1}}},
		{Player: 3, MoveType: &wwv1.GameMove_EndTurn{EndTurn: &wwv1.EndTurnAction{}}},
		{Player: 4},
	}
}

func TestGameMoveOneofColumnRoundTrip(t *testing.T) {
	for _, src := range moves() {
		row, err := gorm.GameMoveToGameMoveGORM(src, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (src.MoveType == nil) != (len(row.MoveType) == 0) {
			t.Errorf("player %d: MoveType column %q, want it set only when the oneof is", src.Player, row.MoveType)
		}
		back, err := gorm.GameMoveFromGameMoveGORM(nil, row, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(back.ProtoReflect().Interface(), src) {
			t.Errorf("round trip gave %v, want %v", back, src)
		}
	}
}

// TestGameMoveOneofColumnReadsWholeMoveJSON reads a column holding the whole move's protojson,
// which lilbattle's decorator wrote before dal filled the column. Only the oneof is taken.
func TestGameMoveOneofColumnReadsWholeMoveJSON(t *testing.T) {
	old := moves()[0]
	b, err := protojson.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	back, err := gorm.GameMoveFromGameMoveGORM(nil, &gorm.GameMoveGORM{Player: 9, MoveType: b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(back.GetMoveUnit(), old.GetMoveUnit()) || back.Player != 9 {
		t.Errorf("got move %v from player %d, want %v from player 9", back.GetMoveUnit(), back.Player, old.GetMoveUnit())
	}
}

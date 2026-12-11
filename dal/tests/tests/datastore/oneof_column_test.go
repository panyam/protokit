package datastore

import (
	"testing"

	"github.com/panyam/protokit/dal/tests/gen/datastore/datastore"
	v1 "github.com/panyam/protokit/dal/tests/gen/go/weewar/v1"
	"google.golang.org/protobuf/proto"
)

func TestGameMoveOneofColumnRoundTrip(t *testing.T) {
	for _, src := range []*v1.GameMove{
		{Player: 1, MoveType: &v1.GameMove_MoveUnit{MoveUnit: &v1.MoveUnitAction{FromQ: 1, ToR: 4}}},
		{Player: 2, MoveType: &v1.GameMove_EndTurn{EndTurn: &v1.EndTurnAction{}}},
		{Player: 3},
	} {
		entity, err := datastore.GameMoveToGameMoveDatastore(src, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		back, err := datastore.GameMoveFromGameMoveDatastore(nil, entity, nil)
		if err != nil {
			t.Fatal(err)
		}
		if back.MoveType == nil && src.MoveType != nil || !proto.Equal(back.GetMoveUnit(), src.GetMoveUnit()) || (back.GetEndTurn() == nil) != (src.GetEndTurn() == nil) {
			t.Errorf("player %d: move type %v, want %v", src.Player, back.MoveType, src.MoveType)
		}
	}
}

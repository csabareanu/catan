package execution

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"catan.local/game-engine/internal/board"
)

func TestApplyBuildRoadCommandAcceptsLegalConnections(t *testing.T) {
	tests := []struct {
		name    string
		edgeID  string
		prepare func(*TurnState)
	}{
		{
			name:   "from own settlement",
			edgeID: "edge:from-building",
		},
		{
			name:   "from own road",
			edgeID: "edge:from-road",
		},
		{
			name:   "from own city",
			edgeID: "edge:from-city",
			prepare: func(state *TurnState) {
				state.Players[0].Cities = append(state.Players[0].Cities, "vertex:city")
			},
		},
		{
			name:   "ends at opponent building from own side",
			edgeID: "edge:ends-at-opponent",
			prepare: func(state *TurnState) {
				state.Players[1].Settlements = append(state.Players[1].Settlements, "vertex:opponent-building")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newRoadBuildTestState()
			if test.prepare != nil {
				test.prepare(&state)
			}
			before := cloneTurnState(state)
			command := BuildRoadCommand{ActingSeatNumber: state.ActiveSeatNumber, RoadEdgeID: test.edgeID}

			first, err := ApplyBuildRoadCommand(state, command, 20)
			if err != nil {
				t.Fatalf("ApplyBuildRoadCommand() error = %v", err)
			}
			repeated, err := ApplyBuildRoadCommand(state, command, 20)
			if err != nil {
				t.Fatalf("repeated ApplyBuildRoadCommand() error = %v", err)
			}
			if !reflect.DeepEqual(repeated, first) {
				t.Fatal("identical state, command, and event sequence produced different results")
			}
			if !reflect.DeepEqual(state, before) {
				t.Fatal("ApplyBuildRoadCommand() mutated its input state")
			}

			player := turnPlayerBySeat(t, first.State.Players, state.ActiveSeatNumber)
			if player.Resources.Lumber != 1 || player.Resources.Brick != 1 {
				t.Errorf("resources after build = %+v, want one lumber and one brick remaining", player.Resources)
			}
			if len(player.Roads) != 2 || player.Roads[len(player.Roads)-1] != test.edgeID {
				t.Errorf("roads after build = %v, want existing road and %q", player.Roads, test.edgeID)
			}
			if first.Command.CommandType != BuildRoadCommandType || first.Command.ActingSeatNumber != state.ActiveSeatNumber {
				t.Errorf("result command = %+v, want %s by seat %d", first.Command, BuildRoadCommandType, state.ActiveSeatNumber)
			}
			if len(first.Events) != 1 {
				t.Fatalf("event count = %d, want one road-built event", len(first.Events))
			}
			event := first.Events[0]
			if event.Sequence != 20 || event.EventType != RoadBuiltEventType || event.Visibility != VisibilityPublic || event.VisibleToSeatNumber != nil {
				t.Errorf("road event metadata = %+v, want public %s event at sequence 20", event, RoadBuiltEventType)
			}
			payload, ok := event.Payload.(RoadBuiltPayload)
			if !ok || payload.SeatNumber != state.ActiveSeatNumber || payload.RoadEdgeID != test.edgeID {
				t.Errorf("road event payload = %#v, want seat %d and edge %q", event.Payload, state.ActiveSeatNumber, test.edgeID)
			}
		})
	}
}

func TestApplyBuildRoadCommandRejectsIllegalCommandsAtomically(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*TurnState) BuildRoadCommand
		wantErr error
	}{
		{
			name: "unknown edge",
			prepare: func(state *TurnState) BuildRoadCommand {
				return roadBuildTestCommand(state, "edge:missing")
			},
			wantErr: ErrUnknownRoadEdge,
		},
		{
			name: "occupied edge",
			prepare: func(state *TurnState) BuildRoadCommand {
				return roadBuildTestCommand(state, "edge:opponent-road")
			},
			wantErr: ErrOccupiedRoadEdge,
		},
		{
			name: "insufficient resources",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.Players[0].Resources.Brick = 0
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "road supply exhausted",
			prepare: func(state *TurnState) BuildRoadCommand {
				for index := len(state.Players[0].Roads); index < RoadPieceLimit; index++ {
					firstVertexID := fmt.Sprintf("vertex:extra-%d-a", index)
					secondVertexID := fmt.Sprintf("vertex:extra-%d-b", index)
					edgeID := fmt.Sprintf("edge:extra-%d", index)
					state.Board.Vertices = append(state.Board.Vertices, board.Vertex{ID: firstVertexID}, board.Vertex{ID: secondVertexID})
					state.Board.Edges = append(state.Board.Edges, board.Edge{ID: edgeID, VertexIDs: [2]string{firstVertexID, secondVertexID}})
					state.Players[0].Roads = append(state.Players[0].Roads, edgeID)
				}
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrRoadSupplyExhausted,
		},
		{
			name: "wrong seat",
			prepare: func(state *TurnState) BuildRoadCommand {
				return BuildRoadCommand{ActingSeatNumber: 2, RoadEdgeID: "edge:from-building"}
			},
			wantErr: ErrWrongActiveSeat,
		},
		{
			name: "wrong phase",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.TurnPhase = TurnPhaseAwaitingRoll
				state.LastRoll = nil
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrInvalidTurnPhase,
		},
		{
			name: "AI-controlled seat",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.Seats[0].ControllerType = ControllerAI
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrBuildCommandRequiresHuman,
		},
		{
			name: "blocked continuation beyond opponent building",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.Players[1].Settlements = append(state.Players[1].Settlements, "vertex:road-end")
				return roadBuildTestCommand(state, "edge:blocked-continuation")
			},
			wantErr: ErrRoadBuildNotConnected,
		},
		{
			name: "empty edge ID",
			prepare: func(state *TurnState) BuildRoadCommand {
				return roadBuildTestCommand(state, "")
			},
			wantErr: ErrInvalidRoadBuildCommand,
		},
		{
			name: "malformed duplicate board edge ID",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.Board.Edges = append(state.Board.Edges, state.Board.Edges[0])
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrInvalidTurnState,
		},
		{
			name: "settlement and city share a vertex",
			prepare: func(state *TurnState) BuildRoadCommand {
				state.Players[0].Cities = append(state.Players[0].Cities, "vertex:building")
				return roadBuildTestCommand(state, "edge:from-building")
			},
			wantErr: ErrInvalidTurnState,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newRoadBuildTestState()
			command := test.prepare(&state)
			before := cloneTurnState(state)

			result, err := ApplyBuildRoadCommand(state, command, 20)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("ApplyBuildRoadCommand() error = %v, want %v", err, test.wantErr)
			}
			if !reflect.DeepEqual(result, TurnResult{}) {
				t.Errorf("rejected command returned a partial result: %+v", result)
			}
			if !reflect.DeepEqual(state, before) {
				t.Fatal("rejected ApplyBuildRoadCommand() mutated its input state")
			}
		})
	}
}

func TestApplyBuildRoadCommandAllowsMultipleBuildsDuringOneActionPhase(t *testing.T) {
	state := newRoadBuildTestState()
	first, err := ApplyBuildRoadCommand(state, roadBuildTestCommand(&state, "edge:from-building"), 20)
	if err != nil {
		t.Fatalf("first ApplyBuildRoadCommand() error = %v", err)
	}
	second, err := ApplyBuildRoadCommand(first.State, roadBuildTestCommand(&first.State, "edge:from-road"), 21)
	if err != nil {
		t.Fatalf("second ApplyBuildRoadCommand() error = %v", err)
	}
	player := turnPlayerBySeat(t, second.State.Players, state.ActiveSeatNumber)
	if player.Resources.Lumber != 0 || player.Resources.Brick != 0 || len(player.Roads) != 3 {
		t.Errorf("state after two builds = resources %+v, roads %v; want no build resources and three roads", player.Resources, player.Roads)
	}
	if second.State.TurnPhase != TurnPhaseAction || len(second.Events) != 1 || second.Events[0].Sequence != 21 {
		t.Errorf("second build transition = phase %q and events %+v, want action phase and event 21", second.State.TurnPhase, second.Events)
	}
}

func TestApplyBuildSettlementCommandAcceptsLegalPlacement(t *testing.T) {
	state := newSettlementBuildTestState()
	before := cloneTurnState(state)
	command := buildSettlementTestCommand(&state, "vertex:road-extension")

	first, err := ApplyBuildSettlementCommand(state, command, 30)
	if err != nil {
		t.Fatalf("ApplyBuildSettlementCommand() error = %v", err)
	}
	repeated, err := ApplyBuildSettlementCommand(state, command, 30)
	if err != nil {
		t.Fatalf("repeated ApplyBuildSettlementCommand() error = %v", err)
	}
	if !reflect.DeepEqual(repeated, first) {
		t.Fatal("identical state, command, and event sequence produced different results")
	}
	if !reflect.DeepEqual(state, before) {
		t.Fatal("ApplyBuildSettlementCommand() mutated its input state")
	}

	player := turnPlayerBySeat(t, first.State.Players, state.ActiveSeatNumber)
	wantResources := ResourceCounts{Lumber: 1, Wool: 1, Grain: 1, Brick: 1}
	if player.Resources != wantResources {
		t.Errorf("resources after build = %+v, want %+v", player.Resources, wantResources)
	}
	if len(player.Settlements) != 2 || player.Settlements[1] != command.SettlementVertexID {
		t.Errorf("settlements after build = %v, want new settlement at %q", player.Settlements, command.SettlementVertexID)
	}
	if first.Command.CommandType != BuildSettlementCommandType || first.Command.ActingSeatNumber != state.ActiveSeatNumber {
		t.Errorf("result command = %+v, want %s by seat %d", first.Command, BuildSettlementCommandType, state.ActiveSeatNumber)
	}
	if len(first.Events) != 1 {
		t.Fatalf("event count = %d, want one settlement-built event", len(first.Events))
	}
	event := first.Events[0]
	if event.Sequence != 30 || event.EventType != SettlementBuiltEventType || event.Visibility != VisibilityPublic || event.VisibleToSeatNumber != nil {
		t.Errorf("settlement event metadata = %+v, want public %s event at sequence 30", event, SettlementBuiltEventType)
	}
	payload, ok := event.Payload.(SettlementBuiltPayload)
	if !ok || payload.SeatNumber != state.ActiveSeatNumber || payload.SettlementVertexID != command.SettlementVertexID {
		t.Errorf("settlement event payload = %#v, want seat %d and vertex %q", event.Payload, state.ActiveSeatNumber, command.SettlementVertexID)
	}
}

func TestApplyBuildSettlementCommandRejectsIllegalCommandsAtomically(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*TurnState) BuildSettlementCommand
		wantErr error
	}{
		{
			name: "unknown vertex",
			prepare: func(state *TurnState) BuildSettlementCommand {
				return buildSettlementTestCommand(state, "vertex:missing")
			},
			wantErr: ErrUnknownSettlementVertex,
		},
		{
			name: "occupied vertex",
			prepare: func(state *TurnState) BuildSettlementCommand {
				return buildSettlementTestCommand(state, "vertex:building")
			},
			wantErr: ErrOccupiedSettlementVertex,
		},
		{
			name: "opponent owns target vertex",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Players[1].Settlements = append(state.Players[1].Settlements, "vertex:road-extension")
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrOccupiedSettlementVertex,
		},
		{
			name: "adjacent to settlement",
			prepare: func(state *TurnState) BuildSettlementCommand {
				return buildSettlementTestCommand(state, "vertex:road-end")
			},
			wantErr: ErrAdjacentSettlement,
		},
		{
			name: "adjacent to city",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Board.Edges = append(state.Board.Edges, board.Edge{
					ID:        "edge:settlement-adjacent-city",
					VertexIDs: [2]string{"vertex:road-extension", "vertex:city"},
				})
				state.Players[0].Cities = append(state.Players[0].Cities, "vertex:city")
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrAdjacentSettlement,
		},
		{
			name: "not connected to own road",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Board.Vertices = append(state.Board.Vertices, board.Vertex{ID: "vertex:isolated"})
				return buildSettlementTestCommand(state, "vertex:isolated")
			},
			wantErr: ErrSettlementBuildNotConnected,
		},
		{
			name: "insufficient lumber",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Players[0].Resources.Lumber = 0
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "insufficient brick",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Players[0].Resources.Brick = 0
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "insufficient wool",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Players[0].Resources.Wool = 0
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "insufficient grain",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Players[0].Resources.Grain = 0
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "settlement supply exhausted",
			prepare: func(state *TurnState) BuildSettlementCommand {
				for index := 1; index < SettlementPieceLimit; index++ {
					vertexID := fmt.Sprintf("vertex:extra-settlement-%d", index)
					state.Board.Vertices = append(state.Board.Vertices, board.Vertex{ID: vertexID})
					state.Players[0].Settlements = append(state.Players[0].Settlements, vertexID)
				}
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrSettlementSupplyExhausted,
		},
		{
			name: "wrong seat",
			prepare: func(state *TurnState) BuildSettlementCommand {
				return BuildSettlementCommand{ActingSeatNumber: 2, SettlementVertexID: "vertex:road-extension"}
			},
			wantErr: ErrWrongActiveSeat,
		},
		{
			name: "wrong phase",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.TurnPhase = TurnPhaseAwaitingRoll
				state.LastRoll = nil
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrInvalidTurnPhase,
		},
		{
			name: "AI-controlled seat",
			prepare: func(state *TurnState) BuildSettlementCommand {
				state.Seats[0].ControllerType = ControllerAI
				return buildSettlementTestCommand(state, "vertex:road-extension")
			},
			wantErr: ErrBuildCommandRequiresHuman,
		},
		{
			name: "empty vertex ID",
			prepare: func(state *TurnState) BuildSettlementCommand {
				return buildSettlementTestCommand(state, "")
			},
			wantErr: ErrInvalidSettlementBuildCommand,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newSettlementBuildTestState()
			command := test.prepare(&state)
			before := cloneTurnState(state)

			result, err := ApplyBuildSettlementCommand(state, command, 30)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("ApplyBuildSettlementCommand() error = %v, want %v", err, test.wantErr)
			}
			if !reflect.DeepEqual(result, TurnResult{}) {
				t.Errorf("rejected command returned a partial result: %+v", result)
			}
			if !reflect.DeepEqual(state, before) {
				t.Fatal("rejected ApplyBuildSettlementCommand() mutated its input state")
			}
		})
	}
}

func TestApplyUpgradeCityCommandReplacesSettlementDeterministically(t *testing.T) {
	state := newCityUpgradeTestState()
	before := cloneTurnState(state)
	command := upgradeCityTestCommand(&state, "vertex:building")

	first, err := ApplyUpgradeCityCommand(state, command, 40)
	if err != nil {
		t.Fatalf("ApplyUpgradeCityCommand() error = %v", err)
	}
	repeated, err := ApplyUpgradeCityCommand(state, command, 40)
	if err != nil {
		t.Fatalf("repeated ApplyUpgradeCityCommand() error = %v", err)
	}
	if !reflect.DeepEqual(repeated, first) {
		t.Fatal("identical state, command, and event sequence produced different results")
	}
	if !reflect.DeepEqual(state, before) {
		t.Fatal("ApplyUpgradeCityCommand() mutated its input state")
	}

	player := turnPlayerBySeat(t, first.State.Players, state.ActiveSeatNumber)
	if len(player.Settlements) != 0 || !reflect.DeepEqual(player.Cities, []string{"vertex:building"}) {
		t.Errorf("structures after upgrade = settlements %v, cities %v", player.Settlements, player.Cities)
	}
	wantResources := ResourceCounts{Grain: 2, Ore: 2}
	if player.Resources != wantResources {
		t.Errorf("resources after upgrade = %+v, want %+v", player.Resources, wantResources)
	}
	if first.Command.CommandType != UpgradeCityCommandType || first.Command.ActingSeatNumber != state.ActiveSeatNumber {
		t.Errorf("result command = %+v, want %s by seat %d", first.Command, UpgradeCityCommandType, state.ActiveSeatNumber)
	}
	if len(first.Events) != 1 {
		t.Fatalf("event count = %d, want one city-upgraded event", len(first.Events))
	}
	event := first.Events[0]
	if event.Sequence != 40 || event.EventType != CityUpgradedEventType || event.Visibility != VisibilityPublic || event.VisibleToSeatNumber != nil {
		t.Errorf("city event metadata = %+v, want public %s event at sequence 40", event, CityUpgradedEventType)
	}
	payload, ok := event.Payload.(CityUpgradedPayload)
	if !ok || payload.SeatNumber != state.ActiveSeatNumber || payload.SettlementVertexID != command.SettlementVertexID {
		t.Errorf("city event payload = %#v, want seat %d and vertex %q", event.Payload, state.ActiveSeatNumber, command.SettlementVertexID)
	}
}

func TestApplyUpgradeCityCommandRejectsIllegalCommandsAtomically(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*TurnState) UpgradeCityCommand
		wantErr error
	}{
		{
			name: "unknown vertex",
			prepare: func(state *TurnState) UpgradeCityCommand {
				return upgradeCityTestCommand(state, "vertex:missing")
			},
			wantErr: ErrUnknownSettlementVertex,
		},
		{
			name: "no owned settlement at vertex",
			prepare: func(state *TurnState) UpgradeCityCommand {
				return upgradeCityTestCommand(state, "vertex:city")
			},
			wantErr: ErrCityUpgradeRequiresOwnedSettlement,
		},
		{
			name: "opponent owns settlement",
			prepare: func(state *TurnState) UpgradeCityCommand {
				state.Players[1].Settlements = append(state.Players[1].Settlements, "vertex:opponent-building")
				return upgradeCityTestCommand(state, "vertex:opponent-building")
			},
			wantErr: ErrCityUpgradeRequiresOwnedSettlement,
		},
		{
			name: "insufficient grain",
			prepare: func(state *TurnState) UpgradeCityCommand {
				state.Players[0].Resources.Grain = 1
				return upgradeCityTestCommand(state, "vertex:building")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "insufficient ore",
			prepare: func(state *TurnState) UpgradeCityCommand {
				state.Players[0].Resources.Ore = 2
				return upgradeCityTestCommand(state, "vertex:building")
			},
			wantErr: ErrInsufficientBuildResources,
		},
		{
			name: "city supply exhausted",
			prepare: func(state *TurnState) UpgradeCityCommand {
				for index := 0; index < CityPieceLimit; index++ {
					vertexID := fmt.Sprintf("vertex:extra-city-%d", index)
					state.Board.Vertices = append(state.Board.Vertices, board.Vertex{ID: vertexID})
					state.Players[0].Cities = append(state.Players[0].Cities, vertexID)
				}
				return upgradeCityTestCommand(state, "vertex:building")
			},
			wantErr: ErrCitySupplyExhausted,
		},
		{
			name: "wrong seat",
			prepare: func(state *TurnState) UpgradeCityCommand {
				return UpgradeCityCommand{ActingSeatNumber: 2, SettlementVertexID: "vertex:building"}
			},
			wantErr: ErrWrongActiveSeat,
		},
		{
			name: "wrong phase",
			prepare: func(state *TurnState) UpgradeCityCommand {
				state.TurnPhase = TurnPhaseAwaitingRoll
				state.LastRoll = nil
				return upgradeCityTestCommand(state, "vertex:building")
			},
			wantErr: ErrInvalidTurnPhase,
		},
		{
			name: "AI-controlled seat",
			prepare: func(state *TurnState) UpgradeCityCommand {
				state.Seats[0].ControllerType = ControllerAI
				return upgradeCityTestCommand(state, "vertex:building")
			},
			wantErr: ErrBuildCommandRequiresHuman,
		},
		{
			name: "empty vertex ID",
			prepare: func(state *TurnState) UpgradeCityCommand {
				return upgradeCityTestCommand(state, "")
			},
			wantErr: ErrInvalidCityUpgradeCommand,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newCityUpgradeTestState()
			command := test.prepare(&state)
			before := cloneTurnState(state)

			result, err := ApplyUpgradeCityCommand(state, command, 40)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("ApplyUpgradeCityCommand() error = %v, want %v", err, test.wantErr)
			}
			if !reflect.DeepEqual(result, TurnResult{}) {
				t.Errorf("rejected command returned a partial result: %+v", result)
			}
			if !reflect.DeepEqual(state, before) {
				t.Fatal("rejected ApplyUpgradeCityCommand() mutated its input state")
			}
		})
	}
}

func TestCityUpgradeReturnsSettlementPieceForAnotherBuild(t *testing.T) {
	state := newFiveSettlementBuildTestState()
	command := buildSettlementTestCommand(&state, "vertex:road-extension")
	before := cloneTurnState(state)
	if result, err := ApplyBuildSettlementCommand(state, command, 50); !errors.Is(err, ErrSettlementSupplyExhausted) {
		t.Fatalf("settlement build with full supply = result %+v, error %v; want exhausted supply", result, err)
	}
	if !reflect.DeepEqual(state, before) {
		t.Fatal("rejected settlement build mutated its input state")
	}

	city, err := ApplyUpgradeCityCommand(state, upgradeCityTestCommand(&state, "vertex:building"), 50)
	if err != nil {
		t.Fatalf("ApplyUpgradeCityCommand() error = %v", err)
	}
	afterSettlement, err := ApplyBuildSettlementCommand(city.State, buildSettlementTestCommand(&city.State, "vertex:road-extension"), 51)
	if err != nil {
		t.Fatalf("settlement build after city upgrade = %v", err)
	}
	player := turnPlayerBySeat(t, afterSettlement.State.Players, state.ActiveSeatNumber)
	if len(player.Settlements) != SettlementPieceLimit || len(player.Cities) != 1 {
		t.Errorf("structures after city and settlement = %d settlements, %d cities; want %d and 1", len(player.Settlements), len(player.Cities), SettlementPieceLimit)
	}
}

func newSettlementBuildTestState() TurnState {
	state := newRoadBuildTestState()
	state.Players[0].Resources = ResourceCounts{Lumber: 2, Wool: 2, Grain: 2, Brick: 2}
	state.Players[0].Roads = append(state.Players[0].Roads, "edge:from-road")
	return state
}

func newCityUpgradeTestState() TurnState {
	state := newRoadBuildTestState()
	state.Players[0].Resources = ResourceCounts{Grain: 4, Ore: 5}
	return state
}

func newFiveSettlementBuildTestState() TurnState {
	state := newSettlementBuildTestState()
	state.Players[0].Resources = ResourceCounts{Lumber: 1, Wool: 1, Grain: 3, Brick: 1, Ore: 3}
	for index := 1; index < SettlementPieceLimit; index++ {
		settlementID := fmt.Sprintf("vertex:pool-settlement-%d", index)
		roadEndID := fmt.Sprintf("vertex:pool-road-end-%d", index)
		edgeID := fmt.Sprintf("edge:pool-road-%d", index)
		state.Board.Vertices = append(state.Board.Vertices, board.Vertex{ID: settlementID}, board.Vertex{ID: roadEndID})
		state.Board.Edges = append(state.Board.Edges, board.Edge{ID: edgeID, VertexIDs: [2]string{settlementID, roadEndID}})
		state.Players[0].Settlements = append(state.Players[0].Settlements, settlementID)
		state.Players[0].Roads = append(state.Players[0].Roads, edgeID)
	}
	return state
}

func buildSettlementTestCommand(state *TurnState, vertexID string) BuildSettlementCommand {
	return BuildSettlementCommand{ActingSeatNumber: state.ActiveSeatNumber, SettlementVertexID: vertexID}
}

func upgradeCityTestCommand(state *TurnState, vertexID string) UpgradeCityCommand {
	return UpgradeCityCommand{ActingSeatNumber: state.ActiveSeatNumber, SettlementVertexID: vertexID}
}

func newRoadBuildTestState() TurnState {
	return TurnState{
		Phase:            PhaseNormalTurn,
		SeatOrder:        []int{1, 2, 3},
		Round:            1,
		TurnNumber:       1,
		ActiveSeatNumber: 1,
		TurnPhase:        TurnPhaseAction,
		RobberPosition:   "hex:desert",
		LastRoll:         &DiceRoll{DieOne: 1, DieTwo: 1, Total: 2},
		Board: board.Board{
			Seed:       "2",
			RulesetKey: "base",
			MapKey:     "standard",
			Vertices: []board.Vertex{
				{ID: "vertex:building"},
				{ID: "vertex:road-end"},
				{ID: "vertex:building-end"},
				{ID: "vertex:road-extension"},
				{ID: "vertex:opponent-building"},
				{ID: "vertex:blocked-end"},
				{ID: "vertex:city"},
				{ID: "vertex:city-road-end"},
				{ID: "vertex:opponent-road-start"},
				{ID: "vertex:opponent-road-end"},
			},
			Edges: []board.Edge{
				{ID: "edge:own-road", VertexIDs: [2]string{"vertex:building", "vertex:road-end"}},
				{ID: "edge:from-building", VertexIDs: [2]string{"vertex:building", "vertex:building-end"}},
				{ID: "edge:from-road", VertexIDs: [2]string{"vertex:road-end", "vertex:road-extension"}},
				{ID: "edge:ends-at-opponent", VertexIDs: [2]string{"vertex:building", "vertex:opponent-building"}},
				{ID: "edge:blocked-continuation", VertexIDs: [2]string{"vertex:road-end", "vertex:blocked-end"}},
				{ID: "edge:from-city", VertexIDs: [2]string{"vertex:city", "vertex:city-road-end"}},
				{ID: "edge:opponent-road", VertexIDs: [2]string{"vertex:opponent-road-start", "vertex:opponent-road-end"}},
			},
		},
		Seats: []Seat{
			{SeatNumber: 1, ControllerType: ControllerHuman},
			{SeatNumber: 2, ControllerType: ControllerAI},
			{SeatNumber: 3, ControllerType: ControllerAI},
		},
		Players: []TurnPlayerState{
			{
				SeatNumber:  1,
				Resources:   ResourceCounts{Lumber: 2, Brick: 2},
				Settlements: []string{"vertex:building"},
				Roads:       []string{"edge:own-road"},
				Cities:      []string{},
			},
			{SeatNumber: 2, Resources: ResourceCounts{}, Settlements: []string{}, Roads: []string{"edge:opponent-road"}, Cities: []string{}},
			{SeatNumber: 3, Resources: ResourceCounts{}, Settlements: []string{}, Roads: []string{}, Cities: []string{}},
		},
	}
}

func roadBuildTestCommand(state *TurnState, edgeID string) BuildRoadCommand {
	return BuildRoadCommand{ActingSeatNumber: state.ActiveSeatNumber, RoadEdgeID: edgeID}
}

func turnPlayerBySeat(t *testing.T, players []TurnPlayerState, seatNumber int) TurnPlayerState {
	t.Helper()
	for _, player := range players {
		if player.SeatNumber == seatNumber {
			return player
		}
	}
	t.Fatalf("no player state for seat %d", seatNumber)
	return TurnPlayerState{}
}

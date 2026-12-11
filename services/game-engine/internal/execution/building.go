package execution

import (
	"errors"
	"fmt"

	"catan.local/game-engine/internal/board"
)

const (
	BuildRoadCommandType       = "build_road.v1"
	BuildSettlementCommandType = "build_settlement.v1"
	UpgradeCityCommandType     = "upgrade_city.v1"
	RoadBuiltEventType         = "road_built.v1"
	SettlementBuiltEventType   = "settlement_built.v1"
	CityUpgradedEventType      = "city_upgraded.v1"
	RoadPieceLimit             = 15
	SettlementPieceLimit       = 5
	CityPieceLimit             = 4
)

var (
	ErrInvalidRoadBuildCommand            = errors.New("invalid road build command")
	ErrInvalidSettlementBuildCommand      = errors.New("invalid settlement build command")
	ErrInvalidCityUpgradeCommand          = errors.New("invalid city upgrade command")
	ErrBuildCommandRequiresHuman          = errors.New("build command requires a human-controlled seat")
	ErrRoadBuildNotConnected              = errors.New("road is not connected to the active seat's network")
	ErrSettlementBuildNotConnected        = errors.New("settlement is not connected to the active seat's road")
	ErrCityUpgradeRequiresOwnedSettlement = errors.New("city upgrade requires the active seat's settlement")
	ErrRoadSupplyExhausted                = errors.New("road piece supply exhausted")
	ErrSettlementSupplyExhausted          = errors.New("settlement piece supply exhausted")
	ErrCitySupplyExhausted                = errors.New("city piece supply exhausted")
	ErrInsufficientBuildResources         = errors.New("insufficient resources for build")
)

// BuildRoadCommand identifies one road edge selected by the active seat.
type BuildRoadCommand struct {
	ActingSeatNumber int
	RoadEdgeID       string
}

// RoadBuiltPayload identifies a newly built road without exposing resource
// balances or the cost paid by the seat.
type RoadBuiltPayload struct {
	SeatNumber int
	RoadEdgeID string
}

func (RoadBuiltPayload) turnEventPayload() {}

// BuildSettlementCommand identifies one vertex selected for a settlement.
type BuildSettlementCommand struct {
	ActingSeatNumber   int
	SettlementVertexID string
}

// SettlementBuiltPayload identifies a newly built settlement without
// exposing resource balances or the cost paid by the seat.
type SettlementBuiltPayload struct {
	SeatNumber         int
	SettlementVertexID string
}

func (SettlementBuiltPayload) turnEventPayload() {}

// UpgradeCityCommand identifies one settlement owned by the active seat.
type UpgradeCityCommand struct {
	ActingSeatNumber   int
	SettlementVertexID string
}

// CityUpgradedPayload identifies a settlement replaced by a city.
type CityUpgradedPayload struct {
	SeatNumber         int
	SettlementVertexID string
}

func (CityUpgradedPayload) turnEventPayload() {}

type buildingIndexes struct {
	vertices           map[string]struct{}
	edges              map[string]board.Edge
	occupiedEdges      map[string]int
	buildingOwners     map[string]int
	activeRoadVertices map[string]struct{}
}

// ApplyBuildRoadCommand validates and applies one road build without mutating
// the supplied state.
func ApplyBuildRoadCommand(state TurnState, command BuildRoadCommand, nextEventSequence int) (TurnResult, error) {
	if err := validateNextEventSequence(nextEventSequence, 1); err != nil {
		return TurnResult{}, err
	}
	playerIndex, err := validateHumanBuildCommandState(state, command.ActingSeatNumber, "a road")
	if err != nil {
		return TurnResult{}, err
	}
	if command.RoadEdgeID == "" {
		return TurnResult{}, fmt.Errorf("%w: road edge ID is required", ErrInvalidRoadBuildCommand)
	}

	indexes, err := indexBuildingState(state)
	if err != nil {
		return TurnResult{}, err
	}
	road, exists := indexes.edges[command.RoadEdgeID]
	if !exists {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrUnknownRoadEdge, command.RoadEdgeID)
	}
	if _, occupied := indexes.occupiedEdges[command.RoadEdgeID]; occupied {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrOccupiedRoadEdge, command.RoadEdgeID)
	}
	if !roadBuildConnectsToNetwork(road, state.ActiveSeatNumber, indexes) {
		return TurnResult{}, fmt.Errorf("%w: edge %q", ErrRoadBuildNotConnected, command.RoadEdgeID)
	}

	player := state.Players[playerIndex]
	if len(player.Roads) >= RoadPieceLimit {
		return TurnResult{}, fmt.Errorf("%w: seat %d already has %d roads", ErrRoadSupplyExhausted, player.SeatNumber, len(player.Roads))
	}
	if player.Resources.Lumber < 1 || player.Resources.Brick < 1 {
		return TurnResult{}, fmt.Errorf("%w: road costs 1 lumber and 1 brick", ErrInsufficientBuildResources)
	}

	nextState := cloneTurnState(state)
	nextPlayer := &nextState.Players[playerIndex]
	nextPlayer.Resources.Lumber--
	nextPlayer.Resources.Brick--
	nextPlayer.Roads = append(nextPlayer.Roads, command.RoadEdgeID)

	event := TurnEvent{
		Sequence:   nextEventSequence,
		EventType:  RoadBuiltEventType,
		Payload:    RoadBuiltPayload{SeatNumber: command.ActingSeatNumber, RoadEdgeID: command.RoadEdgeID},
		Visibility: VisibilityPublic,
	}
	return newTurnResult(nextState, []TurnEvent{event}, TurnCommand{
		CommandType:      BuildRoadCommandType,
		ActingSeatNumber: command.ActingSeatNumber,
	}), nil
}

// ApplyBuildSettlementCommand validates and applies one settlement build
// without mutating the supplied state.
func ApplyBuildSettlementCommand(state TurnState, command BuildSettlementCommand, nextEventSequence int) (TurnResult, error) {
	if err := validateNextEventSequence(nextEventSequence, 1); err != nil {
		return TurnResult{}, err
	}
	playerIndex, err := validateHumanBuildCommandState(state, command.ActingSeatNumber, "a settlement")
	if err != nil {
		return TurnResult{}, err
	}
	if command.SettlementVertexID == "" {
		return TurnResult{}, fmt.Errorf("%w: settlement vertex ID is required", ErrInvalidSettlementBuildCommand)
	}

	indexes, err := indexBuildingState(state)
	if err != nil {
		return TurnResult{}, err
	}
	vertexID := command.SettlementVertexID
	if _, exists := indexes.vertices[vertexID]; !exists {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrUnknownSettlementVertex, vertexID)
	}
	if _, occupied := indexes.buildingOwners[vertexID]; occupied {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrOccupiedSettlementVertex, vertexID)
	}
	if settlementBuildHasAdjacentBuilding(state.Board.Edges, vertexID, indexes.buildingOwners) {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrAdjacentSettlement, vertexID)
	}
	if _, connected := indexes.activeRoadVertices[vertexID]; !connected {
		return TurnResult{}, fmt.Errorf("%w: vertex %q", ErrSettlementBuildNotConnected, vertexID)
	}

	player := state.Players[playerIndex]
	if len(player.Settlements) >= SettlementPieceLimit {
		return TurnResult{}, fmt.Errorf("%w: seat %d already has %d settlements", ErrSettlementSupplyExhausted, player.SeatNumber, len(player.Settlements))
	}
	if player.Resources.Lumber < 1 || player.Resources.Brick < 1 || player.Resources.Wool < 1 || player.Resources.Grain < 1 {
		return TurnResult{}, fmt.Errorf("%w: settlement costs 1 lumber, 1 brick, 1 wool, and 1 grain", ErrInsufficientBuildResources)
	}

	nextState := cloneTurnState(state)
	nextPlayer := &nextState.Players[playerIndex]
	nextPlayer.Resources.Lumber--
	nextPlayer.Resources.Brick--
	nextPlayer.Resources.Wool--
	nextPlayer.Resources.Grain--
	nextPlayer.Settlements = append(nextPlayer.Settlements, vertexID)

	event := TurnEvent{
		Sequence:   nextEventSequence,
		EventType:  SettlementBuiltEventType,
		Payload:    SettlementBuiltPayload{SeatNumber: command.ActingSeatNumber, SettlementVertexID: vertexID},
		Visibility: VisibilityPublic,
	}
	return newTurnResult(nextState, []TurnEvent{event}, TurnCommand{
		CommandType:      BuildSettlementCommandType,
		ActingSeatNumber: command.ActingSeatNumber,
	}), nil
}

// ApplyUpgradeCityCommand replaces one of the active seat's settlements with
// a city without mutating the supplied state.
func ApplyUpgradeCityCommand(state TurnState, command UpgradeCityCommand, nextEventSequence int) (TurnResult, error) {
	if err := validateNextEventSequence(nextEventSequence, 1); err != nil {
		return TurnResult{}, err
	}
	playerIndex, err := validateHumanBuildCommandState(state, command.ActingSeatNumber, "a city")
	if err != nil {
		return TurnResult{}, err
	}
	if command.SettlementVertexID == "" {
		return TurnResult{}, fmt.Errorf("%w: settlement vertex ID is required", ErrInvalidCityUpgradeCommand)
	}

	indexes, err := indexBuildingState(state)
	if err != nil {
		return TurnResult{}, err
	}
	vertexID := command.SettlementVertexID
	if _, exists := indexes.vertices[vertexID]; !exists {
		return TurnResult{}, fmt.Errorf("%w: %q", ErrUnknownSettlementVertex, vertexID)
	}

	player := state.Players[playerIndex]
	settlementIndex := -1
	for index, settlementVertexID := range player.Settlements {
		if settlementVertexID == vertexID {
			settlementIndex = index
			break
		}
	}
	if settlementIndex < 0 {
		return TurnResult{}, fmt.Errorf("%w: seat %d does not own a settlement at %q", ErrCityUpgradeRequiresOwnedSettlement, player.SeatNumber, vertexID)
	}
	if len(player.Cities) >= CityPieceLimit {
		return TurnResult{}, fmt.Errorf("%w: seat %d already has %d cities", ErrCitySupplyExhausted, player.SeatNumber, len(player.Cities))
	}
	if player.Resources.Grain < 2 || player.Resources.Ore < 3 {
		return TurnResult{}, fmt.Errorf("%w: city costs 2 grain and 3 ore", ErrInsufficientBuildResources)
	}

	nextState := cloneTurnState(state)
	nextPlayer := &nextState.Players[playerIndex]
	nextPlayer.Resources.Grain -= 2
	nextPlayer.Resources.Ore -= 3
	nextPlayer.Settlements = append(nextPlayer.Settlements[:settlementIndex], nextPlayer.Settlements[settlementIndex+1:]...)
	nextPlayer.Cities = append(nextPlayer.Cities, vertexID)

	event := TurnEvent{
		Sequence:   nextEventSequence,
		EventType:  CityUpgradedEventType,
		Payload:    CityUpgradedPayload{SeatNumber: command.ActingSeatNumber, SettlementVertexID: vertexID},
		Visibility: VisibilityPublic,
	}
	return newTurnResult(nextState, []TurnEvent{event}, TurnCommand{
		CommandType:      UpgradeCityCommandType,
		ActingSeatNumber: command.ActingSeatNumber,
	}), nil
}

func validateHumanBuildCommandState(state TurnState, actingSeatNumber int, piece string) (int, error) {
	if err := validateTurnState(state); err != nil {
		return -1, err
	}
	if actingSeatNumber != state.ActiveSeatNumber {
		return -1, fmt.Errorf("%w: seat %d, active seat is %d", ErrWrongActiveSeat, actingSeatNumber, state.ActiveSeatNumber)
	}
	if state.TurnPhase != TurnPhaseAction {
		return -1, fmt.Errorf("%w: cannot build %s during %q", ErrInvalidTurnPhase, piece, state.TurnPhase)
	}
	if !isHumanSeat(state.Seats, state.ActiveSeatNumber) {
		return -1, fmt.Errorf("%w: seat %d is AI-controlled", ErrBuildCommandRequiresHuman, state.ActiveSeatNumber)
	}
	playerIndex := turnPlayerIndex(state.Players, state.ActiveSeatNumber)
	if playerIndex < 0 {
		return -1, fmt.Errorf("%w: active seat %d has no player state", ErrInvalidTurnState, state.ActiveSeatNumber)
	}
	return playerIndex, nil
}

func indexBuildingState(state TurnState) (buildingIndexes, error) {
	vertices := make(map[string]struct{}, len(state.Board.Vertices))
	for _, vertex := range state.Board.Vertices {
		if vertex.ID == "" {
			return buildingIndexes{}, fmt.Errorf("%w: board contains an empty vertex ID", ErrInvalidTurnState)
		}
		if _, exists := vertices[vertex.ID]; exists {
			return buildingIndexes{}, fmt.Errorf("%w: board repeats vertex %q", ErrInvalidTurnState, vertex.ID)
		}
		vertices[vertex.ID] = struct{}{}
	}

	indexes := buildingIndexes{
		vertices:           vertices,
		edges:              make(map[string]board.Edge, len(state.Board.Edges)),
		occupiedEdges:      make(map[string]int),
		buildingOwners:     make(map[string]int),
		activeRoadVertices: make(map[string]struct{}),
	}
	for _, edge := range state.Board.Edges {
		if edge.ID == "" || edge.VertexIDs[0] == "" || edge.VertexIDs[1] == "" || edge.VertexIDs[0] == edge.VertexIDs[1] {
			return buildingIndexes{}, fmt.Errorf("%w: board contains malformed edge %q", ErrInvalidTurnState, edge.ID)
		}
		if _, exists := indexes.edges[edge.ID]; exists {
			return buildingIndexes{}, fmt.Errorf("%w: board repeats edge %q", ErrInvalidTurnState, edge.ID)
		}
		for _, vertexID := range edge.VertexIDs {
			if _, exists := vertices[vertexID]; !exists {
				return buildingIndexes{}, fmt.Errorf("%w: edge %q uses unknown vertex %q", ErrInvalidTurnState, edge.ID, vertexID)
			}
		}
		indexes.edges[edge.ID] = edge
	}

	for _, player := range state.Players {
		for _, vertexID := range player.Settlements {
			if err := addBuilding(indexes.buildingOwners, vertices, vertexID, player.SeatNumber); err != nil {
				return buildingIndexes{}, err
			}
		}
		for _, vertexID := range player.Cities {
			if err := addBuilding(indexes.buildingOwners, vertices, vertexID, player.SeatNumber); err != nil {
				return buildingIndexes{}, err
			}
		}
		for _, edgeID := range player.Roads {
			edge, exists := indexes.edges[edgeID]
			if !exists {
				return buildingIndexes{}, fmt.Errorf("%w: seat %d road uses unknown edge %q", ErrInvalidTurnState, player.SeatNumber, edgeID)
			}
			if owner, occupied := indexes.occupiedEdges[edgeID]; occupied {
				return buildingIndexes{}, fmt.Errorf("%w: edge %q is assigned to seats %d and %d", ErrInvalidTurnState, edgeID, owner, player.SeatNumber)
			}
			indexes.occupiedEdges[edgeID] = player.SeatNumber
			if player.SeatNumber == state.ActiveSeatNumber {
				indexes.activeRoadVertices[edge.VertexIDs[0]] = struct{}{}
				indexes.activeRoadVertices[edge.VertexIDs[1]] = struct{}{}
			}
		}
	}

	return indexes, nil
}

func settlementBuildHasAdjacentBuilding(edges []board.Edge, vertexID string, buildingOwners map[string]int) bool {
	for _, edge := range edges {
		if edge.VertexIDs[0] == vertexID {
			if _, occupied := buildingOwners[edge.VertexIDs[1]]; occupied {
				return true
			}
		}
		if edge.VertexIDs[1] == vertexID {
			if _, occupied := buildingOwners[edge.VertexIDs[0]]; occupied {
				return true
			}
		}
	}
	return false
}

func addBuilding(
	owners map[string]int,
	vertices map[string]struct{},
	vertexID string,
	seatNumber int,
) error {
	if _, exists := vertices[vertexID]; !exists {
		return fmt.Errorf("%w: seat %d building uses unknown vertex %q", ErrInvalidTurnState, seatNumber, vertexID)
	}
	if owner, occupied := owners[vertexID]; occupied {
		return fmt.Errorf("%w: vertex %q is assigned to seats %d and %d or multiple building types", ErrInvalidTurnState, vertexID, owner, seatNumber)
	}
	owners[vertexID] = seatNumber
	return nil
}

func roadBuildConnectsToNetwork(road board.Edge, activeSeatNumber int, indexes buildingIndexes) bool {
	for _, vertexID := range road.VertexIDs {
		if owner, occupied := indexes.buildingOwners[vertexID]; occupied {
			if owner == activeSeatNumber {
				return true
			}
			continue
		}
		if _, connected := indexes.activeRoadVertices[vertexID]; connected {
			return true
		}
	}
	return false
}

func isHumanSeat(seats []Seat, seatNumber int) bool {
	for _, seat := range seats {
		if seat.SeatNumber == seatNumber {
			return seat.ControllerType == ControllerHuman
		}
	}
	return false
}

func turnPlayerIndex(players []TurnPlayerState, seatNumber int) int {
	for index, player := range players {
		if player.SeatNumber == seatNumber {
			return index
		}
	}
	return -1
}

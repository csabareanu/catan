package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"catan.local/game-engine/internal/execution"
)

const turnCommandSchemaVersion = "1"

var errInvalidTurnCommandPayload = errors.New("invalid turn command payload")

type turnCommandRequest struct {
	StateSchemaVersion string           `json:"state_schema_version"`
	State              json.RawMessage  `json:"state"`
	NextEventSequence  int              `json:"next_event_sequence"`
	Command            turnCommandInput `json:"command"`
}

type turnCommandInput struct {
	CommandType      string          `json:"command_type"`
	ActingSeatNumber int             `json:"acting_seat_number"`
	Payload          json.RawMessage `json:"payload"`
}

type buildRoadCommandPayload struct {
	RoadEdgeID string `json:"road_edge_id"`
}

type buildSettlementCommandPayload struct {
	SettlementVertexID string `json:"settlement_vertex_id"`
}

type upgradeCityCommandPayload struct {
	SettlementVertexID string `json:"settlement_vertex_id"`
}

type turnCommandEnvelope struct {
	Data turnCommandResponse `json:"data"`
}

type turnCommandResponse struct {
	TurnCommandSchemaVersion string              `json:"turn_command_schema_version"`
	ExecutionSchemaVersion   string              `json:"execution_schema_version"`
	CommandType              string              `json:"command_type"`
	ActingSeatNumber         int                 `json:"acting_seat_number"`
	StateSchemaVersion       string              `json:"state_schema_version"`
	State                    turnStateResponse   `json:"state"`
	Events                   []turnEventResponse `json:"events"`
}

type turnStateRequest struct {
	Phase            string                   `json:"phase"`
	SeatOrder        []int                    `json:"seat_order"`
	Round            int                      `json:"round"`
	TurnNumber       int                      `json:"turn_number"`
	ActiveSeatNumber int                      `json:"active_seat_number"`
	TurnPhase        string                   `json:"turn_phase"`
	RobberPosition   string                   `json:"robber_position"`
	LastRoll         *turnDiceRollRequest     `json:"last_roll"`
	Board            boardResponse            `json:"board"`
	Seats            []placementSeatRequest   `json:"seats"`
	Players          []turnPlayerStateRequest `json:"players"`
}

type turnDiceRollRequest struct {
	DieOne int `json:"die_one"`
	DieTwo int `json:"die_two"`
	Total  int `json:"total"`
}

type turnPlayerStateRequest struct {
	SeatNumber  int                       `json:"seat_number"`
	Resources   placementResourcesRequest `json:"resources"`
	Settlements []string                  `json:"settlements"`
	Roads       []string                  `json:"roads"`
	Cities      []string                  `json:"cities"`
}

type turnStateResponse struct {
	Phase            string                    `json:"phase"`
	SeatOrder        []int                     `json:"seat_order"`
	Round            int                       `json:"round"`
	TurnNumber       int                       `json:"turn_number"`
	ActiveSeatNumber int                       `json:"active_seat_number"`
	TurnPhase        string                    `json:"turn_phase"`
	RobberPosition   string                    `json:"robber_position"`
	LastRoll         *turnDiceRollResponse     `json:"last_roll"`
	Board            boardResponse             `json:"board"`
	Seats            []seatResponse            `json:"seats"`
	Players          []turnPlayerStateResponse `json:"players"`
}

type turnDiceRollResponse struct {
	DieOne int `json:"die_one"`
	DieTwo int `json:"die_two"`
	Total  int `json:"total"`
}

type turnPlayerStateResponse struct {
	SeatNumber  int                    `json:"seat_number"`
	Resources   resourceCountsResponse `json:"resources"`
	Settlements []string               `json:"settlements"`
	Roads       []string               `json:"roads"`
	Cities      []string               `json:"cities"`
}

type turnEventResponse struct {
	Sequence            int    `json:"sequence"`
	EventType           string `json:"event_type"`
	Payload             any    `json:"payload"`
	Visibility          string `json:"visibility"`
	VisibleToSeatNumber *int   `json:"visible_to_seat_number"`
}

type turnStartedPayloadResponse struct {
	SeatNumber int `json:"seat_number"`
	Round      int `json:"round"`
	TurnNumber int `json:"turn_number"`
}

type turnEndedPayloadResponse struct {
	SeatNumber int `json:"seat_number"`
	Round      int `json:"round"`
	TurnNumber int `json:"turn_number"`
}

type diceRolledPayloadResponse struct {
	SeatNumber int `json:"seat_number"`
	DieOne     int `json:"die_one"`
	DieTwo     int `json:"die_two"`
	Total      int `json:"total"`
}

type resourcesProducedPayloadResponse struct {
	SeatNumber int                    `json:"seat_number"`
	Delta      resourceCountsResponse `json:"delta"`
}

type robberRequiredPayloadResponse struct {
	SeatNumber int `json:"seat_number"`
}

type roadBuiltPayloadResponse struct {
	SeatNumber int    `json:"seat_number"`
	RoadEdgeID string `json:"road_edge_id"`
}

type settlementBuiltPayloadResponse struct {
	SeatNumber         int    `json:"seat_number"`
	SettlementVertexID string `json:"settlement_vertex_id"`
}

type cityUpgradedPayloadResponse struct {
	SeatNumber         int    `json:"seat_number"`
	SettlementVertexID string `json:"settlement_vertex_id"`
}

func turnCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported for this endpoint.")
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodySize))
	var request turnCommandRequest
	if err := decoder.Decode(&request); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
			return
		}
		var typeError *json.UnmarshalTypeError
		if errors.As(err, &typeError) {
			writeError(w, http.StatusUnprocessableEntity, "invalid_request", "Turn command fields must use their documented JSON types.")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "The request body must contain valid JSON.")
		return
	}
	var trailingValue json.RawMessage
	if err := decoder.Decode(&trailingValue); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "The request body must contain a single JSON value.")
		return
	}
	if !isBuildTurnCommandType(request.Command.CommandType) && !isEmptyJSONObject(request.Command.Payload) {
		writeError(w, http.StatusUnprocessableEntity, "invalid_request", "Turn command payload must be an empty JSON object.")
		return
	}
	if request.StateSchemaVersion != execution.PlacementStateSchemaVersion && request.StateSchemaVersion != execution.TurnStateSchemaVersion {
		writeError(w, http.StatusUnprocessableEntity, "unsupported_state_schema_version", "The state_schema_version must be state-v2 or state-v3.")
		return
	}

	command := execution.TurnCommand{
		CommandType:      request.Command.CommandType,
		ActingSeatNumber: request.Command.ActingSeatNumber,
	}
	var result execution.TurnResult
	var err error
	switch request.StateSchemaVersion {
	case execution.PlacementStateSchemaVersion:
		var placementRequest placementStateRequest
		if err := json.Unmarshal(request.State, &placementRequest); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_state", "The supplied state is not a valid state-v2 setup state.")
			return
		}
		state, stateErr := toExecutionPlacementState(placementRequest)
		if stateErr != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_state", "The supplied state is not a valid state-v2 setup state.")
			return
		}
		result, err = execution.StartNormalTurn(state, command, request.NextEventSequence)
	case execution.TurnStateSchemaVersion:
		var turnRequest turnStateRequest
		if err := json.Unmarshal(request.State, &turnRequest); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_state", "The supplied state is not a valid state-v3 turn state.")
			return
		}
		state, stateErr := toExecutionTurnState(turnRequest)
		if stateErr != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_state", "The supplied state is not a valid state-v3 turn state.")
			return
		}
		result, err = applyVersionedTurnCommand(state, command, request.Command.Payload, request.NextEventSequence)
	}
	if err != nil {
		if errors.Is(err, errInvalidTurnCommandPayload) {
			writeError(w, http.StatusUnprocessableEntity, "invalid_request", "Turn command payload does not match the command's documented fields.")
			return
		}
		writeTurnCommandError(w, err)
		return
	}

	response, err := toTurnCommandResponse(result)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "turn_command_failed", "The turn command result could not be serialized.")
		return
	}
	writeJSON(w, http.StatusOK, turnCommandEnvelope{Data: response})
}

func isEmptyJSONObject(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("{}"))
}

func isBuildTurnCommandType(commandType string) bool {
	switch commandType {
	case execution.BuildRoadCommandType, execution.BuildSettlementCommandType, execution.UpgradeCityCommandType:
		return true
	default:
		return false
	}
}

func applyVersionedTurnCommand(state execution.TurnState, command execution.TurnCommand, rawPayload json.RawMessage, nextEventSequence int) (execution.TurnResult, error) {
	switch command.CommandType {
	case execution.BuildRoadCommandType:
		var payload buildRoadCommandPayload
		if err := decodeBuildCommandPayload(rawPayload, "road_edge_id", &payload.RoadEdgeID); err != nil {
			return execution.TurnResult{}, err
		}
		if strings.TrimSpace(payload.RoadEdgeID) == "" {
			return execution.TurnResult{}, fmt.Errorf("%w: road_edge_id is required", errInvalidTurnCommandPayload)
		}
		return execution.ApplyBuildRoadCommand(state, execution.BuildRoadCommand{
			ActingSeatNumber: command.ActingSeatNumber,
			RoadEdgeID:       payload.RoadEdgeID,
		}, nextEventSequence)
	case execution.BuildSettlementCommandType:
		var payload buildSettlementCommandPayload
		if err := decodeBuildCommandPayload(rawPayload, "settlement_vertex_id", &payload.SettlementVertexID); err != nil {
			return execution.TurnResult{}, err
		}
		if strings.TrimSpace(payload.SettlementVertexID) == "" {
			return execution.TurnResult{}, fmt.Errorf("%w: settlement_vertex_id is required", errInvalidTurnCommandPayload)
		}
		return execution.ApplyBuildSettlementCommand(state, execution.BuildSettlementCommand{
			ActingSeatNumber:   command.ActingSeatNumber,
			SettlementVertexID: payload.SettlementVertexID,
		}, nextEventSequence)
	case execution.UpgradeCityCommandType:
		var payload upgradeCityCommandPayload
		if err := decodeBuildCommandPayload(rawPayload, "settlement_vertex_id", &payload.SettlementVertexID); err != nil {
			return execution.TurnResult{}, err
		}
		if strings.TrimSpace(payload.SettlementVertexID) == "" {
			return execution.TurnResult{}, fmt.Errorf("%w: settlement_vertex_id is required", errInvalidTurnCommandPayload)
		}
		return execution.ApplyUpgradeCityCommand(state, execution.UpgradeCityCommand{
			ActingSeatNumber:   command.ActingSeatNumber,
			SettlementVertexID: payload.SettlementVertexID,
		}, nextEventSequence)
	default:
		if !isEmptyJSONObject(rawPayload) {
			return execution.TurnResult{}, fmt.Errorf("%w: this command requires an empty payload", errInvalidTurnCommandPayload)
		}
		return execution.ApplyTurnCommand(state, command, nextEventSequence)
	}
}

func decodeBuildCommandPayload(raw json.RawMessage, field string, value any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errInvalidTurnCommandPayload
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	openingToken, err := decoder.Token()
	if err != nil || openingToken != json.Delim('{') || !decoder.More() {
		return errInvalidTurnCommandPayload
	}
	fieldToken, err := decoder.Token()
	fieldName, isString := fieldToken.(string)
	if err != nil || !isString || fieldName != field {
		return errInvalidTurnCommandPayload
	}
	var rawValue json.RawMessage
	if err := decoder.Decode(&rawValue); err != nil || json.Unmarshal(rawValue, value) != nil {
		return errInvalidTurnCommandPayload
	}
	if decoder.More() {
		return errInvalidTurnCommandPayload
	}
	closingToken, err := decoder.Token()
	if err != nil || closingToken != json.Delim('}') {
		return errInvalidTurnCommandPayload
	}
	var trailingValue json.RawMessage
	if err := decoder.Decode(&trailingValue); err != io.EOF {
		return errInvalidTurnCommandPayload
	}
	return nil
}

func toExecutionTurnState(request turnStateRequest) (execution.TurnState, error) {
	if request.SeatOrder == nil || request.Seats == nil || request.Players == nil {
		return execution.TurnState{}, fmt.Errorf("state-v3 is missing turn arrays")
	}
	placementPlayers := make([]placementPlayerRequest, len(request.Players))
	for index, player := range request.Players {
		if player.Settlements == nil || player.Roads == nil || player.Cities == nil {
			return execution.TurnState{}, fmt.Errorf("state-v3 player is missing structure arrays")
		}
		placementPlayers[index] = placementPlayerRequest{
			SeatNumber:  player.SeatNumber,
			Resources:   player.Resources,
			Settlements: player.Settlements,
			Roads:       player.Roads,
		}
	}
	placementState, err := toExecutionPlacementState(placementStateRequest{
		Phase:            request.Phase,
		SeatOrder:        request.SeatOrder,
		Round:            request.Round,
		ActiveSeatNumber: request.ActiveSeatNumber,
		Board:            request.Board,
		Seats:            request.Seats,
		Players:          placementPlayers,
	})
	if err != nil {
		return execution.TurnState{}, err
	}

	state := execution.TurnState{
		Phase:            request.Phase,
		SeatOrder:        placementState.SeatOrder,
		Round:            request.Round,
		TurnNumber:       request.TurnNumber,
		ActiveSeatNumber: request.ActiveSeatNumber,
		TurnPhase:        request.TurnPhase,
		RobberPosition:   request.RobberPosition,
		Board:            placementState.Board,
		Seats:            placementState.Seats,
		Players:          make([]execution.TurnPlayerState, len(request.Players)),
	}
	if request.LastRoll != nil {
		state.LastRoll = &execution.DiceRoll{DieOne: request.LastRoll.DieOne, DieTwo: request.LastRoll.DieTwo, Total: request.LastRoll.Total}
	}
	for index, player := range request.Players {
		state.Players[index] = execution.TurnPlayerState{
			SeatNumber:  player.SeatNumber,
			Resources:   placementState.Players[index].Resources,
			Settlements: append([]string{}, player.Settlements...),
			Roads:       append([]string{}, player.Roads...),
			Cities:      append([]string{}, player.Cities...),
		}
	}
	return state, nil
}

func writeTurnCommandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, execution.ErrWrongActiveSeat):
		writeError(w, http.StatusUnprocessableEntity, "wrong_active_seat", "The command actor is not the active seat.")
	case errors.Is(err, execution.ErrInvalidTurnPhase):
		writeError(w, http.StatusUnprocessableEntity, "invalid_turn_phase", "The command is not allowed during the current turn phase.")
	case errors.Is(err, execution.ErrUnsupportedTurnCommand):
		writeError(w, http.StatusUnprocessableEntity, "unsupported_turn_command", "The requested turn command is not supported.")
	case errors.Is(err, execution.ErrInvalidEventSequence):
		writeError(w, http.StatusUnprocessableEntity, "invalid_event_sequence", "The next event sequence must be a positive, non-overflowing integer.")
	case errors.Is(err, execution.ErrInvalidTurnState):
		writeError(w, http.StatusUnprocessableEntity, "invalid_state", "The supplied state is not valid for the requested turn command.")
	case errors.Is(err, execution.ErrBuildCommandRequiresHuman):
		writeError(w, http.StatusUnprocessableEntity, "active_seat_not_human", "A build command is accepted only for a human-controlled active seat.")
	case errors.Is(err, execution.ErrInvalidRoadBuildCommand), errors.Is(err, execution.ErrInvalidSettlementBuildCommand), errors.Is(err, execution.ErrInvalidCityUpgradeCommand):
		writeError(w, http.StatusUnprocessableEntity, "invalid_request", "The build command payload is invalid.")
	case errors.Is(err, execution.ErrUnknownRoadEdge),
		errors.Is(err, execution.ErrOccupiedRoadEdge),
		errors.Is(err, execution.ErrRoadBuildNotConnected),
		errors.Is(err, execution.ErrRoadSupplyExhausted),
		errors.Is(err, execution.ErrUnknownSettlementVertex),
		errors.Is(err, execution.ErrOccupiedSettlementVertex),
		errors.Is(err, execution.ErrAdjacentSettlement),
		errors.Is(err, execution.ErrSettlementBuildNotConnected),
		errors.Is(err, execution.ErrSettlementSupplyExhausted),
		errors.Is(err, execution.ErrCityUpgradeRequiresOwnedSettlement),
		errors.Is(err, execution.ErrCitySupplyExhausted),
		errors.Is(err, execution.ErrInsufficientBuildResources):
		writeError(w, http.StatusUnprocessableEntity, "illegal_build", "The requested build is not legal in the supplied state.")
	default:
		writeError(w, http.StatusInternalServerError, "turn_command_failed", "The turn command could not be completed.")
	}
}

func toTurnCommandResponse(result execution.TurnResult) (turnCommandResponse, error) {
	events := make([]turnEventResponse, len(result.Events))
	for index, event := range result.Events {
		payload, err := toTurnEventPayloadResponse(event.Payload)
		if err != nil {
			return turnCommandResponse{}, fmt.Errorf("serialize event %q: %w", event.EventType, err)
		}
		events[index] = turnEventResponse{
			Sequence:            event.Sequence,
			EventType:           event.EventType,
			Payload:             payload,
			Visibility:          string(event.Visibility),
			VisibleToSeatNumber: event.VisibleToSeatNumber,
		}
	}
	return turnCommandResponse{
		TurnCommandSchemaVersion: turnCommandSchemaVersion,
		ExecutionSchemaVersion:   result.ExecutionSchemaVersion,
		CommandType:              result.Command.CommandType,
		ActingSeatNumber:         result.Command.ActingSeatNumber,
		StateSchemaVersion:       result.StateSchemaVersion,
		State:                    toTurnStateResponse(result.State),
		Events:                   events,
	}, nil
}

func toTurnStateResponse(state execution.TurnState) turnStateResponse {
	players := make([]turnPlayerStateResponse, len(state.Players))
	for index, player := range state.Players {
		players[index] = turnPlayerStateResponse{
			SeatNumber: player.SeatNumber,
			Resources: resourceCountsResponse{
				Lumber: player.Resources.Lumber,
				Wool:   player.Resources.Wool,
				Grain:  player.Resources.Grain,
				Brick:  player.Resources.Brick,
				Ore:    player.Resources.Ore,
			},
			Settlements: append([]string{}, player.Settlements...),
			Roads:       append([]string{}, player.Roads...),
			Cities:      append([]string{}, player.Cities...),
		}
	}
	var lastRoll *turnDiceRollResponse
	if state.LastRoll != nil {
		lastRoll = &turnDiceRollResponse{DieOne: state.LastRoll.DieOne, DieTwo: state.LastRoll.DieTwo, Total: state.LastRoll.Total}
	}
	return turnStateResponse{
		Phase:            state.Phase,
		SeatOrder:        append([]int{}, state.SeatOrder...),
		Round:            state.Round,
		TurnNumber:       state.TurnNumber,
		ActiveSeatNumber: state.ActiveSeatNumber,
		TurnPhase:        state.TurnPhase,
		RobberPosition:   state.RobberPosition,
		LastRoll:         lastRoll,
		Board:            toBoardResponse(state.Board),
		Seats:            toSeatResponses(state.Seats),
		Players:          players,
	}
}

func toTurnEventPayloadResponse(payload execution.TurnEventPayload) (any, error) {
	switch payload := payload.(type) {
	case execution.TurnStartedPayload:
		return turnStartedPayloadResponse{SeatNumber: payload.SeatNumber, Round: payload.Round, TurnNumber: payload.TurnNumber}, nil
	case execution.TurnEndedPayload:
		return turnEndedPayloadResponse{SeatNumber: payload.SeatNumber, Round: payload.Round, TurnNumber: payload.TurnNumber}, nil
	case execution.DiceRolledPayload:
		return diceRolledPayloadResponse{SeatNumber: payload.SeatNumber, DieOne: payload.DieOne, DieTwo: payload.DieTwo, Total: payload.Total}, nil
	case execution.ResourcesProducedPayload:
		return resourcesProducedPayloadResponse{
			SeatNumber: payload.SeatNumber,
			Delta: resourceCountsResponse{
				Lumber: payload.Delta.Lumber,
				Wool:   payload.Delta.Wool,
				Grain:  payload.Delta.Grain,
				Brick:  payload.Delta.Brick,
				Ore:    payload.Delta.Ore,
			},
		}, nil
	case execution.RobberRequiredPayload:
		return robberRequiredPayloadResponse{SeatNumber: payload.SeatNumber}, nil
	case execution.RoadBuiltPayload:
		return roadBuiltPayloadResponse{SeatNumber: payload.SeatNumber, RoadEdgeID: payload.RoadEdgeID}, nil
	case execution.SettlementBuiltPayload:
		return settlementBuiltPayloadResponse{SeatNumber: payload.SeatNumber, SettlementVertexID: payload.SettlementVertexID}, nil
	case execution.CityUpgradedPayload:
		return cityUpgradedPayloadResponse{SeatNumber: payload.SeatNumber, SettlementVertexID: payload.SettlementVertexID}, nil
	default:
		return nil, fmt.Errorf("unsupported turn event payload %T", payload)
	}
}

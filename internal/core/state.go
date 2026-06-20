package core

import "github.com/tomanator/beart/internal/proto"

var validStates = map[string]bool{
	proto.StateBacklog:    true,
	proto.StateTodo:       true,
	proto.StateInProgress: true,
	proto.StateReview:     true,
	proto.StateDone:       true,
}

var blockerStates = map[string]bool{
	proto.StateInProgress: true,
	proto.StateReview:     true,
	proto.StateDone:       true,
}

func ValidateStateTransition(from, to string, forbidDoneToBacklog bool) *proto.RPCError {
	if !validStates[from] {
		return proto.ErrValidation("state", "invalid from state: "+from)
	}
	if !validStates[to] {
		return proto.ErrValidation("state", "invalid to state: "+to)
	}
	if from == to {
		return nil
	}
	if forbidDoneToBacklog && from == proto.StateDone && to == proto.StateBacklog {
		return proto.ErrStateTransitionInvalid(from, to)
	}
	return nil
}

func NeedsBlockerCheck(from, to string) bool {
	if from == to {
		return false
	}
	if !blockerStates[to] {
		return false
	}
	if to == proto.StateInProgress && from == proto.StateDone {
		return false
	}
	if to == proto.StateReview && from == proto.StateDone {
		return false
	}
	return true
}

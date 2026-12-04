package migration

import (
	"github.com/memran/turbine/turbine/events"
)

type AuditPublisher struct {
	dispatcher *events.Dispatcher
}

func NewAuditPublisher(dispatcher *events.Dispatcher) *AuditPublisher {
	return &AuditPublisher{dispatcher: dispatcher}
}

func (a *AuditPublisher) MigrationApplied(record MigrationRecord) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.applied",
		Payload: map[string]any{
			"name":        record.Name,
			"batch":       record.Batch,
			"duration_ms": record.DurationMS,
			"operator":    record.Operator,
			"source":      record.Source,
		},
	})
}

func (a *AuditPublisher) MigrationRolledBack(record MigrationRecord) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.rolled_back",
		Payload: map[string]any{
			"name":     record.Name,
			"batch":    record.Batch,
			"operator": record.Operator,
			"source":   record.Source,
		},
	})
}

func (a *AuditPublisher) MigrationFailed(name, operator, source string, err error) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.failed",
		Payload: map[string]any{
			"name":     name,
			"error":    err.Error(),
			"operator": operator,
			"source":   source,
		},
	})
}

func (a *AuditPublisher) MigrationLocked(lockedBy string) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.locked",
		Payload: map[string]any{
			"locked_by": lockedBy,
		},
	})
}

package postgres

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
)

// Validate in the same locked draft transaction used for publish/CAS. No
// actor registry call for an ordinary HELP-74-only catalog.
func (s Store) validateRegistryForRelease(ctx context.Context, tx pgx.Tx, rollback int64) error {
	query := `SELECT DISTINCT c.actor_type,c.capability_code,c.required
FROM help_topic t JOIN help_topic_revision r ON r.id=t.draft_revision_id
JOIN help_topic_capability c ON c.topic_revision_id=r.id
WHERE t.code LIKE 'actor.capabilities.%' AND r.status='ACTIVE' LIMIT 1001`
	var args []any
	if rollback>0 {
		query = `SELECT DISTINCT c.actor_type,c.capability_code,c.required
FROM help_catalog_release cr JOIN help_release_topic rt ON rt.release_id=cr.id
JOIN help_topic t ON t.id=rt.topic_id JOIN help_topic_revision r ON r.id=rt.revision_id
JOIN help_topic_capability c ON c.topic_revision_id=r.id
WHERE cr.version=$1 AND t.code LIKE 'actor.capabilities.%' AND r.status='ACTIVE' LIMIT 1001`
		args=[]any{rollback}
	}
	rows,err:=tx.Query(ctx,query,args...)
	if err!=nil { return err }
	var bindings []domain.Capability
	for rows.Next() {
		var b domain.Capability
		if err=rows.Scan(&b.ActorType,&b.Code,&b.Required);err!=nil {rows.Close();return err}
		bindings=append(bindings,b)
	}
	err=rows.Err();rows.Close()
	if err!=nil { return err }
	if len(bindings)>1000 { return domain.ErrInvalid }
	return domain.ValidateRegistryBindings(ctx,s.Registry,bindings)
}

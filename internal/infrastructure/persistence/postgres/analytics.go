package postgres

import (
	"context"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (s Store) RecordUsage(ctx context.Context, e domain.UsageEvent) error {
	if !e.Valid() {
		return domain.ErrInvalid
	}
	if s.Pool == nil {
		return domain.ErrUnavailable
	}
	// Unknown topic dimensions collapse to the empty bucket.
	_, err := s.Pool.Exec(ctx, `INSERT INTO help_usage_daily(date,topic_code,intent_code,locale,channel,outcome,count)
 VALUES ((now() AT TIME ZONE 'UTC')::date,CASE WHEN EXISTS(SELECT 1 FROM help_topic WHERE code=$1) THEN $1 ELSE '' END,$2,$3,$4,$5,1)
 ON CONFLICT(date,topic_code,intent_code,locale,channel,outcome) DO UPDATE SET count=help_usage_daily.count+1`, e.TopicCode, e.Intent, e.Locale, e.Channel, e.Outcome)
	return err
}
func (s Store) ReadUsage(ctx context.Context, q domain.UsageQuery) (domain.UsageReport, error) {
	if !q.Valid() {
		return domain.UsageReport{}, domain.ErrInvalid
	}
	if s.Pool == nil {
		return domain.UsageReport{}, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.UsageReport{}, err
	}
	defer tx.Rollback(ctx)
	out := domain.UsageReport{Items: []domain.DailyUsage{}, MissingTranslations: []domain.MissingTranslation{}}
	rows, err := tx.Query(ctx, `SELECT date::text,topic_code,intent_code,locale,channel,outcome,count FROM help_usage_daily
 WHERE date BETWEEN $1::date AND $2::date ORDER BY date DESC,topic_code,intent_code,locale,channel,outcome LIMIT $3 OFFSET $4`, q.From.Format("2006-01-02"), q.To.Format("2006-01-02"), q.Limit+1, q.Offset)
	if err != nil {
		return domain.UsageReport{}, err
	}
	for rows.Next() {
		var v domain.DailyUsage
		if err = rows.Scan(&v.Date, &v.TopicCode, &v.Intent, &v.Locale, &v.Channel, &v.Outcome, &v.Count); err != nil {
			rows.Close()
			return domain.UsageReport{}, err
		}
		if len(out.Items) == q.Limit {
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.UsageReport{}, err
	}
	rows, err = tx.Query(ctx, `WITH revisions AS (SELECT ar.id FROM help_catalog_state st JOIN help_release_article ra ON ra.release_id=st.active_release_id JOIN help_article_revision ar ON ar.id=ra.revision_id WHERE ar.status='ACTIVE')
 SELECT l.locale,count(r.id) FILTER (WHERE tr.revision_id IS NULL)
 FROM unnest($1::text[]) l(locale) LEFT JOIN revisions r ON true
 LEFT JOIN help_article_translation tr ON tr.revision_id=r.id AND tr.locale=l.locale
 GROUP BY l.locale ORDER BY l.locale`, domain.Locales())
	if err != nil {
		return domain.UsageReport{}, err
	}
	for rows.Next() {
		var v domain.MissingTranslation
		if err = rows.Scan(&v.Locale, &v.Count); err != nil {
			rows.Close()
			return domain.UsageReport{}, err
		}
		out.MissingTranslations = append(out.MissingTranslations, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.UsageReport{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.UsageReport{}, err
	}
	return out, nil
}

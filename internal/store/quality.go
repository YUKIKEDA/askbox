package store

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"slices"
)

func sameFlow(a, b investigation.Flow) bool {
	return slices.EqualFunc(a, b, func(x, y investigation.Node) bool {
		return x.Title == y.Title && x.Text == y.Text && slices.Equal(x.Choices, y.Choices)
	})
}

type Quality struct {
	Reasons                                                                             string
	Provider, Model, System                                                             string
	Total, Unchanged, Edited, Rejected, Failed, Self, Handoff, Reopened, Tokens, Priced int64
	Seconds, USD                                                                        float64
}

// Review outcomes count jobs. Resolution outcomes belong to the latest job only.
func (d DB) Quality() ([]Quality, error) {
	rows, e := d.Query(`WITH metrics AS (
 SELECT j.id,j.question,j.status,j.report,v.result,v.reason,q.solved,
 j.id=(SELECT max(id) FROM jobs WHERE question=j.question) latest,
 EXISTS(SELECT 1 FROM events WHERE question=j.question AND kind='question.handoff') handed
 FROM jobs j JOIN questions q ON j.question=q.id LEFT JOIN verdict v ON v.job=j.id
 WHERE json_extract(j.report,'$.provider')<>'')
 SELECT json_extract(report,'$.provider'),coalesce(json_extract(report,'$.model'),''),coalesce(json_extract(report,'$.system'),''),
 count(*),total(result='unchanged'),total(result='edited'),total(status='reject'),total(status='failed'),coalesce(group_concat(CASE WHEN status='reject' THEN reason END,'、'),''),
 total(latest AND solved AND NOT handed AND status='approve' AND NOT EXISTS(SELECT 1 FROM answers WHERE answers.question=metrics.question)),
 total(latest AND handed),total(latest AND EXISTS(SELECT 1 FROM events WHERE events.question=metrics.question AND kind='question.reopened')),
 total(coalesce(json_extract(report,'$.usage.prompt_tokens'),0)+coalesce(json_extract(report,'$.usage.completion_tokens'),0)),
 coalesce(avg(json_extract(report,'$.millis')),0)/1000.0,
 total((SELECT sum(json_extract(value,'$.usd')) FROM json_each(report,'$.calls'))),
 total((SELECT count(*) FROM json_each(report,'$.calls') WHERE json_extract(value,'$.usd') IS NOT NULL))
 FROM metrics GROUP BY 1,2,3 ORDER BY 4 DESC`)
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }()
	var out []Quality
	for rows.Next() {
		var v Quality
		if e = rows.Scan(&v.Provider, &v.Model, &v.System, &v.Total, &v.Unchanged, &v.Edited, &v.Rejected, &v.Failed, &v.Reasons, &v.Self, &v.Handoff, &v.Reopened, &v.Tokens, &v.Seconds, &v.USD, &v.Priced); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

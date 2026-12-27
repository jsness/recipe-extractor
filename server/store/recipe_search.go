package store

import (
	"context"
	"fmt"
)

type SearchTerm struct {
	Kind    string `json:"kind"`
	Term    string `json:"term"`
	Variant string `json:"variant"`
}

type SearchOptions struct {
	Terms                 []SearchTerm
	Query, Reminder, Sort string
	Any                   bool
	HasReminder           *bool
	Limit, Offset         int
}

type SearchHit struct {
	RecipeSummary
	MatchedIngredients []string
	MatchedReminder    bool
}

type SearchPage struct {
	Results []SearchHit
	Total   int
}

// The same line must contain all words of a single ingredient filter.
// Different filters can match different lines, even across ingredient groups.
func (s *Store) SearchRecipes(ctx context.Context, profileID string, opts SearchOptions) (SearchPage, error) {
	const q = `
 WITH terms AS MATERIALIZED (
   SELECT kind, term, plainto_tsquery('english',variant) AS words
   FROM jsonb_to_recordset($2::jsonb) AS t(kind text,term text,variant text)
 ), candidates AS (
   SELECT id,title,created_at,yield,reminder,ingredients,
     CASE WHEN $3 = '' THEN 0
          WHEN lower(title) = lower($3) THEN 4
          WHEN strpos(lower(title),lower($3)) > 0 THEN 3
          WHEN to_tsvector('english',title) @@ plainto_tsquery('english',$3) THEN 2
          ELSE 0 END AS title_score,
     ($3 <> '' AND strpos(lower(reminder),lower($3)) > 0) IS TRUE AS note_hit
   FROM recipes
   WHERE profile_id=$1
     AND ($4::boolean IS NULL OR (btrim(coalesce(reminder,'')) <> '') = $4)
     AND ($8='' OR strpos(lower(reminder),lower($8)) > 0)
 ), matched AS MATERIALIZED (
   SELECT id,title,created_at,yield,reminder,lines,
     note_hit OR $8<>'' AS matched_note,
     CASE WHEN title_score>0 THEN title_score WHEN query_hit THEN 1 ELSE 0 END AS score
   FROM candidates
   CROSS JOIN LATERAL (
     SELECT array_agg(DISTINCT line ORDER BY line) AS lines,
       bool_or(kind='query') AS query_hit,
       bool_or(kind='exclude') AS excluded,
       count(DISTINCT term) FILTER(WHERE kind='include') AS included
     FROM (
       SELECT v #>> '{}' AS line, to_tsvector('english',v #>> '{}') AS document
       FROM jsonb_path_query(ingredients,'$[*].items[*]') v
     ) items JOIN terms ON document @@ words
   ) hits
   WHERE excluded IS NOT TRUE
     AND ($3='' OR title_score>0 OR query_hit OR note_hit)
     AND (($5 AND included>0) OR included=(SELECT count(DISTINCT term) FROM terms WHERE kind='include'))
 ), page AS (
   SELECT * FROM matched ORDER BY %s LIMIT $6 OFFSET $7
 )
 SELECT (SELECT count(*) FROM matched),id::text,title,created_at,yield,reminder,lines,matched_note
 FROM (VALUES (1)) seed LEFT JOIN page ON true ORDER BY %s`
	order := "score DESC, created_at DESC, lower(title), id"
	switch opts.Sort {
	case "title-asc":
		order = "lower(title), created_at DESC, id"
	case "title-desc":
		order = "lower(title) DESC, created_at DESC, id"
	case "extracted-asc":
		order = "created_at, lower(title), id"
	case "extracted-desc":
		order = "created_at DESC, lower(title), id"
	}
	if opts.Terms == nil {
		opts.Terms = []SearchTerm{}
	}
	// Only the fixed ordering expressions above are interpolated.
	rows, err := s.Pool.Query(ctx, fmt.Sprintf(q, order, order),
		profileID, opts.Terms, opts.Query, opts.HasReminder, opts.Any,
		opts.Limit, opts.Offset, opts.Reminder,
	)
	if err != nil {
		return SearchPage{}, err
	}
	defer rows.Close()
	var page SearchPage
	for rows.Next() {
		var hit SearchHit
		// The left join preserves the total when the requested page is empty.
		if rows.RawValues()[1] == nil {
			err = rows.Scan(&page.Total, nil, nil, nil, nil, nil, nil, nil)
		} else {
			err = rows.Scan(&page.Total, &hit.ID, &hit.Title, &hit.CreatedAt, &hit.Yield, &hit.Reminder, &hit.MatchedIngredients, &hit.MatchedReminder)
			page.Results = append(page.Results, hit)
		}
		if err != nil {
			return SearchPage{}, err
		}
	}
	return page, rows.Err()
}

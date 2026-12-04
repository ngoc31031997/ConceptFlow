#!/usr/bin/env bash
# Backfill: storyboard assets of the old figure kind (now 'prop' after the
# rendering migration) whose concept_id is a character of the project's
# locked Visual Language become kind 'character'. See ADR-0057, decision 11.
#
# Characters come from visual-db: the latest row of visual_concept_versions per
# project, path document -> representation_rules -> characters -> items[].concept_id.
# Assets live in rendering-db: project_assets(project_id, concept_id, kind).
# Only the kind column is written; status, code, version, updated_at stay as is.
# Running it twice changes nothing more (only kind='prop' rows are touched).
#
# Usage:
#   scripts/backfill-asset-character-kind.sh            dry run (default), writes nothing
#   scripts/backfill-asset-character-kind.sh --dry-run  same
#   scripts/backfill-asset-character-kind.sh --apply    perform the update
#
# The dry run also lists rows still on the pre-migration kind 'figure', since
# the migration turns them into 'prop' first; apply changes 'prop' rows only.
set -euo pipefail

mode=dry-run
case "${1:-}" in
  ""|--dry-run) mode=dry-run ;;
  --apply) mode=apply ;;
  -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
  *) echo "unknown argument: $1 (use --dry-run or --apply)" >&2; exit 2 ;;
esac
[ $# -le 1 ] || { echo "too many arguments" >&2; exit 2; }

VISUAL_DB_CONTAINER=${VISUAL_DB_CONTAINER:-visual-db}
RENDERING_DB_CONTAINER=${RENDERING_DB_CONTAINER:-rendering-db}

# psql_in <container> [psql args...]: SQL on stdin; credentials come from the container env.
psql_in() {
  local c=$1; shift
  docker exec -i "$c" sh -c 'psql -X -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"' sh "$@"
}

read -r -d '' pairs_sql <<'SQL' || true
COPY (
  SELECT DISTINCT v.project_id, i.item ->> 'concept_id'
  FROM visual_concept_versions v
  CROSS JOIN LATERAL jsonb_array_elements(
         COALESCE(v.document #> '{representation_rules,characters,items}', '[]'::jsonb)) AS i(item)
  WHERE v.version = (SELECT max(version) FROM visual_concept_versions m WHERE m.project_id = v.project_id)
    AND COALESCE(i.item ->> 'concept_id', '') <> ''
) TO STDOUT WITH (FORMAT csv);
SQL
pairs=$(printf '%s\n' "$pairs_sql" | psql_in "$VISUAL_DB_CONTAINER")

if [ -z "$pairs" ]; then
  echo "no character concept_id found in visual-db; nothing to do"
  exit 0
fi

if [ "$mode" = apply ]; then
  read -r -d '' action <<'SQL' || true
WITH changed AS (
  UPDATE project_assets a SET kind = 'character'
  FROM char_pairs c
  WHERE a.project_id = c.project_id AND a.concept_id = c.concept_id AND a.kind = 'prop'
  RETURNING a.project_id, a.concept_id
)
SELECT 'changed' AS result, project_id, count(*) AS assets, string_agg(concept_id, ', ' ORDER BY concept_id) AS concept_ids
FROM changed GROUP BY project_id ORDER BY project_id;
SQL
else
  read -r -d '' action <<'SQL' || true
SELECT 'would change' AS result, a.project_id, count(*) AS assets,
       string_agg(a.concept_id || ' (' || a.kind || ')', ', ' ORDER BY a.concept_id) AS concept_ids
FROM project_assets a
JOIN char_pairs c ON a.project_id = c.project_id AND a.concept_id = c.concept_id
WHERE a.kind IN ('prop', 'figure')
GROUP BY a.project_id ORDER BY a.project_id;
SQL
fi

echo "mode: $mode"
{
  echo "BEGIN;"
  echo "CREATE TEMP TABLE char_pairs (project_id text NOT NULL, concept_id text NOT NULL) ON COMMIT DROP;"
  echo "COPY char_pairs FROM STDIN WITH (FORMAT csv);"
  printf '%s\n' "$pairs"
  echo '\.'
  printf '%s\n' "$action"
  echo "COMMIT;"
} | psql_in "$RENDERING_DB_CONTAINER" -P footer=off

if [ "$mode" = dry-run ]; then
  echo "dry run: nothing written. Candidates include 'figure' rows (pre-migration); --apply changes 'prop' rows only."
fi

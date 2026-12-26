package search

// withoutTwins narrows a compiled condition to leave out the plain HTTP
// addresses whose HTTPS one is also exported, and says the same. The twin is
// looked for among the rows that match too, or a search for port 80 would lose
// addresses that nothing replaces. By its key in asset, which has the index.
func withoutTwins(where string) string {
	matching := "(" + where + ")"
	return matching + ` AND NOT EXISTS (SELECT 1 FROM (
  SELECT a.program_id, a.kind, a.key, ac.status_code, ac.title FROM ` + From + `
  WHERE ` + matching + ` AND ac.scheme = 'https' AND ac.lifecycle NOT IN ('inactive', 'archived')
) t WHERE ac.scheme = 'http' AND (ac.kind <> 'service' OR ac.port = 80)
  AND t.program_id = ac.program_id AND t.kind = ac.kind
  AND t.key = CASE ac.kind WHEN 'service' THEN regexp_replace(ac.key, ':80/tcp$', ':443/tcp') ELSE 'https' || substr(ac.key, 5) END
  AND ((t.status_code IS NOT DISTINCT FROM ac.status_code AND t.title IS NOT DISTINCT FROM ac.title)
    OR starts_with(ac.final_url, 'https://' || ac.host || '/') OR starts_with(ac.final_url, 'https://' || ac.host || ':80/')))`
}

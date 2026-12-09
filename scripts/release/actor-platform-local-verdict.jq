def verdict: if . then "PASS" else "BLOCKED" end;

$policy[0] as $manifest |
$manifest.local_release as $local |
(try ($guard | fromjson) catch null) as $claim |
(try ($soak | fromjson) catch null) as $measurement |
($checks | map(.id) | sort) as $check_ids |
((($rows | map(.id) | sort) == ($manifest.required_v1_capabilities | sort)) and
    ($rows | length == 14) and
    ($check_ids | length == 24 and length == (unique | length)) and
    ($check_ids == ($local.required_checks | sort)) and
    all($checks[]; .exit_code == 0)) as $complete |
($complete and $claim.promotion_eligible == true and $claim.claim_state == "READY" and
    $claim.observed_final_verdict == $claim.required_final_verdict) as $production_pass |
($complete and $version == $local.version and
    all($rows[]; .local_status == "PASS") and
    ($measurement | .status == "PASS" and .actors == $local.soak.actors and
     .sample_seconds == $local.soak.sample_seconds and .rss.rss_start_kib > 0 and
     .rss.elapsed_ms >= ($local.soak.sample_seconds * 1000) and
     (.rss.rss_peak_kib - .rss.rss_start_kib) <= $local.soak.max_growth_kib and
     (.rss.high_water_end_kib - .rss.high_water_start_kib) <= $local.soak.max_growth_kib)
) as $local_pass |
{schema:"tetra.actor.local-production-audit.v1", target:"linux-x64",
 source_commit:$head, source_tree_git_oid:$tree, elapsed_seconds:$elapsed,
 promotion_eligible:$production_pass, decision:($production_pass | verdict),
 claim_state:$claim, checks:$checks,
 local_release:{version:$version, promotion_eligible:$local_pass, decision:($local_pass | verdict),
    external_legs:$local.external_legs, soak:$measurement},
 capabilities:($rows | map(. + {production_status:($production_pass | verdict)}))}

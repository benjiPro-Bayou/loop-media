-- name: InsertAdvertiser :one
INSERT INTO ads.advertisers (id, name, category, country, account_id, licence_number, created_by)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(category), sqlc.arg(country), sqlc.arg(account_id), sqlc.arg(licence_number), sqlc.arg(created_by))
ON CONFLICT (account_id) DO NOTHING
RETURNING *;

-- name: GetAdvertiser :one
SELECT * FROM ads.advertisers WHERE id = sqlc.arg(id);

-- name: GetAdvertiserForUpdate :one
SELECT * FROM ads.advertisers WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ListAdvertisers :many
SELECT * FROM ads.advertisers
WHERE (sqlc.narg(kyb_status)::text IS NULL OR kyb_status = sqlc.narg(kyb_status)::text)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: DecideKYB :one
UPDATE ads.advertisers
SET kyb_status = sqlc.arg(kyb_status), kyb_note = sqlc.arg(kyb_note), kyb_decided_by = sqlc.arg(decided_by), kyb_decided_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: InsertCampaign :one
INSERT INTO ads.campaigns (id, advertiser_id, name, format, video_id, landing_url, countries, min_age, currency, budget_minor,
                           starts_on, ends_on, created_by, excluded_tags)
VALUES (sqlc.arg(id), sqlc.arg(advertiser_id), sqlc.arg(name), sqlc.arg(format), sqlc.arg(video_id), sqlc.arg(landing_url),
        sqlc.arg(countries), sqlc.arg(min_age), sqlc.arg(currency), sqlc.arg(budget_minor), sqlc.arg(starts_on), sqlc.arg(ends_on),
        sqlc.arg(created_by), sqlc.arg(excluded_tags))
RETURNING *;

-- name: GetCampaign :one
SELECT * FROM ads.campaigns WHERE id = sqlc.arg(id);

-- name: GetCampaignForUpdate :one
SELECT * FROM ads.campaigns WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ListCampaigns :many
-- Newest first; the review queue (status in_review) is oldest first.
SELECT * FROM ads.campaigns
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(advertiser_id)::uuid IS NULL OR advertiser_id = sqlc.narg(advertiser_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (sqlc.arg(oldest_first)::boolean AND (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
       OR (NOT sqlc.arg(oldest_first)::boolean AND (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)))
ORDER BY CASE WHEN sqlc.arg(oldest_first)::boolean THEN created_at END ASC,
         CASE WHEN sqlc.arg(oldest_first)::boolean THEN id END ASC,
         created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ReviewCampaign :one
UPDATE ads.campaigns
SET status = sqlc.arg(status), review_reason = sqlc.arg(review_reason), review_note = sqlc.arg(review_note),
    reviewed_by = sqlc.narg(reviewed_by), reviewed_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: AdsStats :one
SELECT
  (SELECT count(*) FROM ads.campaigns WHERE status = 'in_review')::bigint                                  AS in_review,
  -- The Unix epoch when nothing is waiting.
  COALESCE((SELECT min(created_at) FROM ads.campaigns WHERE status = 'in_review'), 'epoch')::timestamptz      AS oldest_in_review,
  (SELECT count(*) FROM ads.campaigns c WHERE c.reviewed_at >= sqlc.arg(since) AND c.status = 'rejected')::bigint AS rejected_30d,
  (SELECT count(*) FROM ads.campaigns c WHERE c.reviewed_at >= sqlc.arg(since))::bigint                      AS reviewed_30d,
  (SELECT count(*) FROM ads.advertisers WHERE kyb_status = 'pending')::bigint                              AS kyb_pending,
  COALESCE((SELECT min(created_at) FROM ads.advertisers WHERE kyb_status = 'pending'), 'epoch')::timestamptz  AS oldest_kyb_pending,
  (SELECT count(*) FROM ads.campaigns WHERE status = 'approved' AND ends_on >= sqlc.arg(today)::date)::bigint AS running;

-- name: TopRejectReasons :many
SELECT review_reason, count(*)::bigint AS n FROM ads.campaigns
WHERE status = 'rejected' AND reviewed_at >= sqlc.arg(since)
GROUP BY review_reason ORDER BY n DESC, review_reason LIMIT 5;

-- name: ServableCampaigns :many
-- Approved campaigns of verified advertisers running today that target the
-- viewer's country and age and have not reached the daily cap for them;
-- least seen today first.
SELECT c.*, a.name AS advertiser_name, coalesce(i.served, 0)::int AS served_today
FROM ads.campaigns c
JOIN ads.advertisers a ON a.id = c.advertiser_id AND a.kyb_status = 'verified'
LEFT JOIN ads.impressions i ON i.campaign_id = c.id AND i.user_id = sqlc.arg(user_id) AND i.day = sqlc.arg(today)::date
WHERE c.status = 'approved'
  AND sqlc.arg(today)::date BETWEEN c.starts_on AND c.ends_on
  AND sqlc.arg(country)::text = ANY(c.countries)
  AND c.min_age <= sqlc.arg(age)::int
  AND coalesce(i.served, 0) < sqlc.arg(daily_cap)::int
ORDER BY coalesce(i.served, 0), random()
LIMIT sqlc.arg(row_limit);

-- name: RecordImpression :exec
INSERT INTO ads.impressions (campaign_id, user_id, day)
VALUES (sqlc.arg(campaign_id), sqlc.arg(user_id), sqlc.arg(day))
ON CONFLICT (campaign_id, user_id, day) DO UPDATE SET served = ads.impressions.served + 1;

-- name: PurgeImpressions :execrows
DELETE FROM ads.impressions WHERE day < sqlc.arg(before)::date;

-- name: GetAdvertiserByAccount :one
SELECT * FROM ads.advertisers WHERE account_id = sqlc.arg(account_id);

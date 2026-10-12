-- 000007_grandfather_founding_members.down.sql

DELETE FROM subscriptions 
WHERE campaign_id = 'founding_member_3m' 
  AND comp_reason = 'grandfather';

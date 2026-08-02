-- Time-metric goals move from hours to seconds. Amount-metric goals are
-- untouched.
UPDATE report_entries SET goal = goal * 3600 WHERE metric = 'time';

CREATE TABLE weekly_plans (
  profile_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
  week_start DATE NOT NULL CHECK (EXTRACT(ISODOW FROM week_start) = 1),
  revision INTEGER NOT NULL CHECK (revision > 0),
  contents JSONB NOT NULL,
  PRIMARY KEY (profile_id, week_start)
);
